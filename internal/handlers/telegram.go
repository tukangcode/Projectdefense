package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math/rand"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"civil-defense/internal/models"
	"civil-defense/internal/store"
	"civil-defense/internal/telegram"
	"civil-defense/internal/upload"
)

const (
	// tgMaxBody caps the webhook payload. A Telegram update with a caption is a
	// few KB; 256KB leaves generous headroom while making a memory-exhaustion
	// POST pointless.
	tgMaxBody = 256 << 10

	// tgMaxPhoto caps the bytes we will pull from Telegram. Telegram's own photo
	// limit is 10MB; we only ever need the compressed variant.
	tgMaxPhoto = 5 << 20

	// tgDraftTTL is how long an unfinished report stays. Past that it is deleted,
	// so a pin from last week cannot be attached to a new report.
	tgDraftTTL = 24 * time.Hour

	// tgChatsPerHour is the per-chat ingest quota.
	tgChatsPerHour = 10
)

// ---------- webhook ----------

// TelegramWebhook receives Bot API updates.
//
// Security posture, in order of evaluation:
//  1. POST only, JSON only, body capped.
//  2. Constant-time check of X-Telegram-Bot-Api-Secret-Token. If no secret is
//     configured the endpoint fails closed (503) rather than trusting callers.
//  3. update_id must be claimable; replays and Telegram retries are dropped.
//  4. The chat must be on the admin allowlist. An empty allowlist means ingest
//     is off — there is no "allow everyone" mode.
//  5. Per-chat rate limit.
//  6. Only allowlisted chats that complete the guided flow and type back the
//     server-generated Latin passphrase publish a report; staff can still
//     moderate or remove it from the admin panel.
//
// Every branch returns 200 to Telegram unless the request is not
// authentically from Telegram. A non-2xx makes Telegram retry, which would turn
// a rejected message into a retry loop.
func (a *App) TelegramWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		http.Error(w, "unsupported media type", http.StatusUnsupportedMediaType)
		return
	}

	// 1. Authenticate the caller.
	if !a.telegramSecretOK(r) {
		a.Store.LogAudit(r.Context(), nil, "TELEGRAM_REJECTED", "telegram", nil,
			"bad_secret", "", a.clientIP(r), r.UserAgent())
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	// 2. Bound the request body.
	r.Body = http.MaxBytesReader(w, r.Body, tgMaxBody)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		// Too large or truncated: acknowledge so Telegram stops retrying, but do
		// not process it.
		a.Store.LogAudit(r.Context(), nil, "TELEGRAM_REJECTED", "telegram", nil,
			"body_too_large", "", a.clientIP(r), r.UserAgent())
		w.WriteHeader(http.StatusOK)
		return
	}

	var upd telegram.Update
	if err := json.Unmarshal(raw, &upd); err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	if upd.UpdateID == 0 {
		w.WriteHeader(http.StatusOK)
		return
	}

	msg := upd.Message
	var chatID int64
	var kind = "other"
	if msg != nil {
		chatID = msg.Chat.ID
		switch {
		case msg.Location != nil:
			kind = "location"
		case len(msg.Photo) > 0:
			kind = "photo"
		case msg.Document != nil:
			kind = "document"
		case strings.HasPrefix(strings.TrimSpace(msg.Text), "/"):
			kind = "command"
		case strings.TrimSpace(msg.Text) != "":
			kind = "text"
		}
	}

	// 3. Idempotency: first claim wins, everything else is a retry.
	claimed, err := a.Store.ClaimTelegramUpdate(r.Context(), upd.UpdateID, chatID, kind)
	if err != nil {
		log.Printf("telegram: claim update %d: %v", upd.UpdateID, err)
		w.WriteHeader(http.StatusOK)
		return
	}
	if !claimed {
		w.WriteHeader(http.StatusOK)
		return
	}

	finish := func(outcome string, reportID *int64) {
		if err := a.Store.FinishTelegramUpdate(r.Context(), upd.UpdateID, outcome, reportID); err != nil {
			log.Printf("telegram: finish update %d: %v", upd.UpdateID, err)
		}
	}

	if msg == nil || msg.Chat.ID == 0 {
		finish("ignored_no_message", nil)
		w.WriteHeader(http.StatusOK)
		return
	}

	// 4. Chat allowlist. Deny-by-default.
	if !a.telegramChatAllowed(r, chatID) {
		finish("rejected_chat", nil)
		a.Store.LogAudit(r.Context(), nil, "TELEGRAM_REJECTED", "telegram", nil,
			"chat_not_allowed", "", a.clientIP(r), r.UserAgent())
		w.WriteHeader(http.StatusOK)
		return
	}

	// 5. Per-chat quota. Commands are exempt so /start always answers.
	if kind != "command" && a.TelegramChats != nil {
		if ok, wait := a.TelegramChats.Allowed(chatKey(chatID)); !ok {
			finish("rejected_rate", nil)
			a.telegramReply(r, chatID, "Terlalu banyak laporan dari chat ini. Coba lagi dalam "+
				strconv.Itoa(int(wait.Minutes())+1)+" menit.")
			w.WriteHeader(http.StatusOK)
			return
		}
	}

	delivered := true
	switch kind {
	case "command":
		delivered = a.telegramCommand(r, msg)
		finish("command", nil)
	case "location", "text", "photo", "document":
		reportID, outcome := a.telegramStep(r, msg, kind)
		finish(outcome, reportID)
		delivered = outcome != "reply_failed"
	default:
		finish("ignored", nil)
	}

	// A step whose reply never reached the chat must not be acknowledged:
	// Telegram retries an update only while the webhook answers non-2xx, and a
	// retried update is the only way the user gets the message back.
	if !delivered {
		_ = a.Store.ReleaseTelegramUpdate(r.Context(), upd.UpdateID)
		http.Error(w, "reply failed", http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// telegramSecretOK compares the Telegram secret header in constant time.
// It fails closed when no secret is configured.
func (a *App) telegramSecretOK(r *http.Request) bool {
	want := a.Cfg.TelegramWebhookSecret
	if want == "" {
		return false
	}
	got := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

// telegramChatAllowed checks the allowlist. Empty list = ingest disabled.
func (a *App) telegramChatAllowed(r *http.Request, chatID int64) bool {
	if a.Store.GetSetting(r.Context(), store.SettingTelegramEnabled) != "1" {
		return false
	}
	raw := a.Store.GetSetting(r.Context(), store.SettingTelegramAllowedChats)
	if strings.TrimSpace(raw) == "" {
		return false
	}
	target := strconv.FormatInt(chatID, 10)
	for _, part := range strings.FieldsFunc(raw, func(c rune) bool { return c == ',' || c == ';' || unicode.IsSpace(c) }) {
		if strings.TrimSpace(part) == target {
			return true
		}
	}
	return false
}

func chatKey(id int64) string { return "tg:" + strconv.FormatInt(id, 10) }

// telegramReply sends a best-effort answer. Failures are logged without the
// token and never surface to the caller. It reports whether Telegram accepted
// the message.
func (a *App) telegramReply(r *http.Request, chatID int64, text string) bool {
	return a.telegramReplyKeyboard(r, chatID, text, nil)
}

// telegramReplyKeyboard is telegramReply with a keyboard of ready-made answers.
// A nil keyboard clears whatever buttons the previous step left behind. It
// reports whether the message reached Telegram: a step that the user cannot
// see must not be treated as delivered.
func (a *App) telegramReplyKeyboard(r *http.Request, chatID int64, text string, rows [][]string) bool {
	if a.Telegram == nil || !a.Telegram.Enabled() {
		return false
	}
	ctx, cancel := contextWithTimeout(r, 20*time.Second)
	defer cancel()
	if err := a.Telegram.SendMessageKeyboard(ctx, chatID, text, rows); err != nil {
		log.Printf("telegram: reply to %d failed: %v", chatID, err)
		return false
	}
	return true
}

// ---------- guided ingest ----------

// telegramStep advances one chat's draft by a single message.
//
// The order matches the web form: where it happened, what kind of incident,
// what happened, then an optional photo, then an explicit confirmation. A
// report is written only from telegramCommit, so a missing answer can never be
// filled in with a placeholder.
func (a *App) telegramStep(r *http.Request, msg *telegram.Message, kind string) (*int64, string) {
	ctx := r.Context()
	chatID := msg.Chat.ID

	draft, err := a.Store.TelegramDraftByChat(ctx, chatID)
	if err != nil {
		log.Printf("telegram: load draft for chat %d: %v", chatID, err)
		a.telegramReply(r, chatID, "Maaf, ada gangguan. Coba lagi nanti.")
		return nil, "rejected_store_error"
	}
	if draft != nil && telegramDraftExpired(draft) {
		a.discardTelegramPhoto(draft.PhotoPath)
		_ = a.Store.ClearTelegramDraft(ctx, chatID)
		draft = nil
	}
	if draft == nil {
		draft = &store.TelegramDraft{ChatID: chatID, Step: store.TgStepLokasi}
	}

	// A pin answers the location step no matter which step the chat was on, so
	// the reporter can correct the point without starting over.
	if kind == "location" {
		return a.telegramTakeLocation(r, draft, msg)
	}

	// A photo sent before the pin can stand in for it: phone pictures carry the
	// GPS point in their metadata. Once a location exists, a photo is just a
	// photo and falls through to whichever step the chat is on.
	if (kind == "photo" || kind == "document") && (draft.Latitude == nil || draft.Longitude == nil) {
		return a.telegramPhotoAsLocation(r, draft, msg)
	}

	switch draft.Step {
	case store.TgStepKategori:
		return a.telegramTakeCategory(r, draft, msg)
	case store.TgStepKejadian:
		return a.telegramTakeDetail(r, draft, msg)
	case store.TgStepFoto:
		return a.telegramTakePhoto(r, draft, msg, kind)
	case store.TgStepFrasa:
		return a.telegramTakePhrase(r, draft, msg)
	case store.TgStepKonfirmasi:
		return a.telegramTakeConfirm(r, draft, msg, kind)
	default:
		a.telegramReply(r, chatID, tgAskLocation)
		return nil, "awaiting_location"
	}
}

const (
	tgAskLocation = "Langkah 1 dari 5 — Lokasi.\n" +
		"Kirim pin lokasi kejadian (lampiran → Lokasi → Kirim lokasi saat ini).\n" +
		"Atau langsung kirim foto yang diambil dengan GPS aktif — lokasinya dibaca dari foto, lalu foto itu dipakai sebagai lampiran."
	tgAskDetail = "Langkah 3 dari 5 — Kejadian.\n" +
		"Kirim satu pesan: baris pertama judulnya, baris berikutnya ceritakan apa yang terjadi."
	tgAskPhoto = "Langkah 4 dari 5 — Foto (opsional).\n" +
		"Kirim satu foto kejadian, atau ketuk LEWATI bila tidak ada."
	tgAskConfirm = "Ketuk YA untuk mengirim laporan, atau BATAL untuk membuangnya."
)

// telegramTakeLocation records a pin and asks for the category.
func (a *App) telegramTakeLocation(r *http.Request, d *store.TelegramDraft, msg *telegram.Message) (*int64, string) {
	lat, lng := msg.Location.Latitude, msg.Location.Longitude
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		a.telegramReply(r, d.ChatID, "Koordinat tidak valid. Kirim ulang pin lokasinya.")
		return nil, "awaiting_location"
	}
	d.Latitude = &lat
	d.Longitude = &lng
	d.Step = store.TgStepKategori
	// Reply first. Saving only after the chat has actually seen the question
	// means a failed send leaves the draft where it was, so Telegram's retry
	// repeats this same step instead of skipping it.
	if !a.telegramAskCategory(r, d.ChatID, "Lokasi diterima.") {
		return nil, "reply_failed"
	}
	if err := a.Store.SaveTelegramDraft(r.Context(), d); err != nil {
		log.Printf("telegram: save draft for chat %d: %v", d.ChatID, err)
		return nil, "rejected_store_error"
	}
	return nil, "step_kategori"
}

// telegramPhotoAsLocation uses a photo's embedded GPS as the report location.
// The picture is kept, so the reporter is not asked for it again. A photo
// without a GPS tag is rejected and not stored.
func (a *App) telegramPhotoAsLocation(r *http.Request, d *store.TelegramDraft, msg *telegram.Message) (*int64, string) {
	path, raw, err := a.telegramPhoto(r, msg)
	if err != nil {
		if !errors.Is(err, errTelegramPhotoSkipped) {
			log.Printf("telegram: photo for chat %d failed: %v", d.ChatID, err)
		}
		a.telegramReply(r, d.ChatID, "Foto itu tidak bisa dipakai. Kirim pin lokasi, atau foto lain yang diambil dengan GPS aktif.")
		return nil, "awaiting_location"
	}
	lat, lng, ok := upload.GPSFromEXIF(raw)
	if !ok {
		a.discardTelegramPhoto(path)
		a.telegramReply(r, d.ChatID, "Foto ini tidak menyimpan lokasi. Aktifkan lokasi di kamera lalu foto ulang, atau kirim pin.")
		return nil, "awaiting_location"
	}
	if !a.telegramAskCategory(r, d.ChatID, "Lokasi terbaca dari foto.") {
		a.discardTelegramPhoto(path)
		return nil, "reply_failed"
	}
	d.Latitude = &lat
	d.Longitude = &lng
	if d.PhotoPath != "" && d.PhotoPath != path {
		a.discardTelegramPhoto(d.PhotoPath)
	}
	d.PhotoPath = path
	d.Step = store.TgStepKategori
	if err := a.Store.SaveTelegramDraft(r.Context(), d); err != nil {
		a.discardTelegramPhoto(path)
		log.Printf("telegram: save draft for chat %d: %v", d.ChatID, err)
		return nil, "rejected_store_error"
	}
	return nil, "step_kategori"
}

// telegramAskCategory shows one button per active category. Tapping a button
// sends the category name, which matchTelegramCategory already understands.
func (a *App) telegramAskCategory(r *http.Request, chatID int64, prefix string) bool {
	cats, _ := a.Store.ListCategories(r.Context(), true)
	if len(cats) == 0 {
		return a.telegramReply(r, chatID, strings.TrimSpace(prefix+"\n\nBelum ada kategori aktif, jadi laporan belum bisa dikirim."))
	}
	rows := make([][]string, 0, len(cats))
	for _, c := range cats {
		rows = append(rows, []string{c.Name})
	}
	text := "Langkah 2 dari 5 — Kategori.\nKetuk kategori kejadian."
	if prefix != "" {
		text = prefix + "\n\n" + text
	}
	return a.telegramReplyKeyboard(r, chatID, text, rows)
}

// telegramTakeCategory accepts a number or a name and asks what happened.
func (a *App) telegramTakeCategory(r *http.Request, d *store.TelegramDraft, msg *telegram.Message) (*int64, string) {
	cats, _ := a.Store.ListCategories(r.Context(), true)
	if len(cats) == 0 {
		a.telegramReply(r, d.ChatID, "Belum ada kategori aktif, jadi laporan belum bisa dikirim.")
		return nil, "rejected_no_category"
	}
	answer := strings.TrimSpace(msg.Text)
	if answer == "" {
		answer = strings.TrimSpace(msg.Caption)
	}
	cat := matchTelegramCategory(cats, answer)
	if cat == nil {
		a.telegramAskCategory(r, d.ChatID, "Kategori tidak dikenali. Ketuk salah satu tombol.")
		return nil, "awaiting_category"
	}
	if !a.telegramReply(r, d.ChatID, "Kategori: "+cat.Name+"\n\n"+tgAskDetail) {
		return nil, "reply_failed"
	}
	d.CategoryID = cat.ID
	d.Step = store.TgStepKejadian
	if err := a.Store.SaveTelegramDraft(r.Context(), d); err != nil {
		log.Printf("telegram: save draft for chat %d: %v", d.ChatID, err)
		return nil, "rejected_store_error"
	}
	return nil, "step_kejadian"
}

// matchTelegramCategory resolves what the chat replied. A bare number picks
// from the list; otherwise the reply must equal a category name or slug.
func matchTelegramCategory(cats []models.Category, answer string) *models.Category {
	answer = strings.TrimSpace(strings.TrimPrefix(answer, "#"))
	if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(cats) {
		return &cats[n-1]
	}
	for i := range cats {
		if strings.EqualFold(cats[i].Name, answer) || strings.EqualFold(cats[i].Slug, answer) {
			return &cats[i]
		}
	}
	return nil
}

// telegramTakeDetail records the title and description, then asks for a photo.
func (a *App) telegramTakeDetail(r *http.Request, d *store.TelegramDraft, msg *telegram.Message) (*int64, string) {
	body := strings.TrimSpace(msg.Text)
	if body == "" {
		body = strings.TrimSpace(msg.Caption)
	}
	title, desc := splitTelegramBody(body)
	title = clampRunes(title, 160)
	if title == "" {
		a.telegramReply(r, d.ChatID, "Judulnya masih kosong.\n\n"+tgAskDetail)
		return nil, "awaiting_detail"
	}
	d.Title = title
	d.Description = clampRunes(desc, 2000)
	// If the reporter already sent a GPS-tagged photo in step 1, keep it and
	// skip straight to the passphrase step instead of asking for a photo again.
	if d.PhotoPath != "" {
		if !a.telegramAskPhrase(r, d, "Judul dicatat: "+title) {
			return nil, "reply_failed"
		}
		return nil, "step_frasa"
	}
	if !a.telegramReplyKeyboard(r, d.ChatID, "Judul dicatat: "+title+"\n\n"+tgAskPhoto, [][]string{{"LEWATI"}}) {
		return nil, "reply_failed"
	}
	d.Step = store.TgStepFoto
	if err := a.Store.SaveTelegramDraft(r.Context(), d); err != nil {
		log.Printf("telegram: save draft for chat %d: %v", d.ChatID, err)
		return nil, "rejected_store_error"
	}
	return nil, "step_foto"
}

// telegramTakePhoto stores one photo, or moves on when the chat skips it.
func (a *App) telegramTakePhoto(r *http.Request, d *store.TelegramDraft, msg *telegram.Message, kind string) (*int64, string) {
	if telegramIsSkip(msg.Text) || telegramIsSkip(msg.Caption) {
		if !a.telegramAskPhrase(r, d, "") {
			return nil, "reply_failed"
		}
		return nil, "step_frasa"
	}
	if kind != "photo" && kind != "document" {
		if !a.telegramReplyKeyboard(r, d.ChatID, tgAskPhoto, [][]string{{"LEWATI"}}) {
			return nil, "reply_failed"
		}
		return nil, "awaiting_photo"
	}
	path, raw, err := a.telegramPhoto(r, msg)
	if err != nil {
		note := "Foto gagal diunduh. Coba kirim ulang, atau ketuk LEWATI."
		if errors.Is(err, errTelegramPhotoSkipped) {
			note = "Foto itu tidak bisa dipakai (terlalu besar atau bukan gambar)."
		} else {
			log.Printf("telegram: photo for chat %d failed: %v", d.ChatID, err)
		}
		if !a.telegramReplyKeyboard(r, d.ChatID, note+"\n\n"+tgAskPhoto, [][]string{{"LEWATI"}}) {
			return nil, "reply_failed"
		}
		return nil, "awaiting_photo"
	}
	oldPhoto := d.PhotoPath
	d.PhotoPath = path
	// A phone photo can carry the place it was taken. Offer it as the location
	// when the chat has not placed a pin yet, so the reporter can skip the pin.
	if d.Latitude == nil || d.Longitude == nil {
		if lat, lng, ok := upload.GPSFromEXIF(raw); ok {
			d.Latitude = &lat
			d.Longitude = &lng
		}
	}
	if !a.telegramAskPhrase(r, d, "Foto diterima.") {
		a.discardTelegramPhoto(path)
		return nil, "reply_failed"
	}
	if oldPhoto != "" && oldPhoto != path {
		a.discardTelegramPhoto(oldPhoto)
	}
	return nil, "step_frasa"
}

// telegramAskPhrase shows a Latin phrase and waits for the chat to type it
// back. It is the same commitment the registration form asks for, and it has
// no button on purpose: the phrase has to be typed.
func (a *App) telegramAskPhrase(r *http.Request, d *store.TelegramDraft, prefix string) bool {
	if d.Passphrase == "" {
		d.Passphrase = models.LatinPhrases[rand.Intn(len(models.LatinPhrases))]
	}
	d.Step = store.TgStepFrasa
	text := "Langkah 5 dari 5 — ketik ulang frasa ini persis seperti tertulis. " +
		"Begitu benar, laporan langsung tampil di peta:\n\n" + d.Passphrase
	if prefix != "" {
		text = prefix + "\n\n" + text
	}
	if !a.telegramReply(r, d.ChatID, text) {
		return false
	}
	if err := a.Store.SaveTelegramDraft(r.Context(), d); err != nil {
		log.Printf("telegram: save draft for chat %d: %v", d.ChatID, err)
		return false
	}
	return true
}

// telegramTakePhrase checks the typed phrase against the one that was shown. A
// wrong answer rotates in a new phrase, so guessing does not converge.
func (a *App) telegramTakePhrase(r *http.Request, d *store.TelegramDraft, msg *telegram.Message) (*int64, string) {
	if telegramIsNo(msg.Text) {
		return a.telegramTakeConfirm(r, d, msg, "text")
	}
	if normalizeLatin(msg.Text) != normalizeLatin(d.Passphrase) {
		d.Passphrase = ""
		if !a.telegramAskPhrase(r, d, "Belum tepat. Ketik frasa yang baru, persis seperti tertulis.") {
			return nil, "reply_failed"
		}
		return nil, "awaiting_phrase"
	}
	// The phrase is the last gate. A correct line publishes the report at once,
	// so a verified sender does not wait on the moderation queue.
	return a.telegramCommit(r, d, msg)
}

// normalizeLatin compares a typed phrase fairly: case and the spacing around
// commas do not matter, the words do.
func normalizeLatin(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
}

// telegramTakeConfirm writes the report on YA and drops it on BATAL.
func (a *App) telegramTakeConfirm(r *http.Request, d *store.TelegramDraft, msg *telegram.Message, kind string) (*int64, string) {
	answer := strings.TrimSpace(msg.Text)
	switch {
	case telegramIsYes(answer):
		return a.telegramCommit(r, d, msg)
	case telegramIsNo(answer):
		a.discardTelegramPhoto(d.PhotoPath)
		_ = a.Store.ClearTelegramDraft(r.Context(), d.ChatID)
		a.telegramReply(r, d.ChatID, "Laporan dibatalkan. Ketik /lapor untuk mulai lagi.")
		return nil, "cancelled"
	default:
		// A new photo at this point replaces the one already stored.
		if kind == "photo" || kind == "document" {
			d.Step = store.TgStepFoto
			return a.telegramTakePhoto(r, d, msg, kind)
		}
		a.telegramShowSummary(r, d, "")
		return nil, "awaiting_confirm"
	}
}

// telegramShowSummary renders the draft back to the chat with Kirim and Batal
// buttons, so confirming is a tap rather than a typed word.
func (a *App) telegramShowSummary(r *http.Request, d *store.TelegramDraft, prefix string) {
	catName := "(tidak diketahui)"
	if cat, _ := a.Store.GetCategory(r.Context(), d.CategoryID); cat != nil {
		catName = cat.Name
	}
	photo := "tidak ada"
	if d.PhotoPath != "" {
		photo = "ada"
	}
	text := "Periksa laporan Anda:\n\n" +
		"Judul: " + d.Title + "\n" +
		"Kategori: " + catName + "\n" +
		"Kronologi: " + telegramDescOrEmpty(d.Description) + "\n" +
		"Foto: " + photo + "\n\n" +
		tgAskConfirm
	if prefix != "" {
		text = prefix + "\n\n" + text
	}
	a.telegramReplyKeyboard(r, d.ChatID, text, [][]string{{"YA", "BATAL"}})
}

func telegramDescOrEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(tidak diisi)"
	}
	return s
}

// telegramCommit writes the finished draft as a verified report after the
// allowlisted sender passes the passphrase step. It refuses to invent anything:
// a draft missing its pin, category, or title is not a report.
func (a *App) telegramCommit(r *http.Request, d *store.TelegramDraft, msg *telegram.Message) (*int64, string) {
	ctx := r.Context()
	if d.Latitude == nil || d.Longitude == nil || d.CategoryID == 0 || strings.TrimSpace(d.Title) == "" {
		a.telegramReply(r, d.ChatID, "Laporan belum lengkap. Kirim /batal lalu /lapor untuk mengulang.")
		return nil, "rejected_incomplete"
	}
	cat, _ := a.Store.GetCategory(ctx, d.CategoryID)
	if cat == nil {
		a.telegramReply(r, d.ChatID, "Kategori itu sudah tidak ada. Kirim /batal lalu mulai lagi.")
		return nil, "rejected_no_category"
	}

	now := time.Now().Format("2006-01-02 15:04:05")
	region := a.Store.ResolveRegionName(ctx, *d.Latitude, *d.Longitude)
	if region == "" {
		region = "Tenggarong"
	}
	chatID := d.ChatID
	rep := &models.Report{
		Title:           d.Title,
		CategoryID:      cat.ID,
		Description:     d.Description,
		LocationName:    d.LocationName,
		Latitude:        d.Latitude,
		Longitude:       d.Longitude,
		Region:          region,
		IncidentTime:    now,
		Source:          "Telegram",
		PhotoPath:       d.PhotoPath,
		Status:          "diverifikasi",
		ExpiresAt:       store.ComputeExpiresAt(now, cat.DefaultTTLHours),
		ReporterName:    telegramDisplayName(msg),
		ReporterContact: telegramContact(msg),
	}
	rep.TelegramChatID = &chatID
	rep.TelegramMessageID = &msg.MessageID

	id, err := a.Store.CreateReport(ctx, rep)
	if err != nil {
		log.Printf("telegram: create report for chat %d: %v", chatID, err)
		a.telegramReply(r, chatID, "Maaf, laporan gagal disimpan. Ketik ulang frasanya untuk mencoba lagi.")
		return nil, "rejected_store_error"
	}
	_ = a.Store.ClearTelegramDraft(ctx, chatID)

	if a.TelegramChats != nil {
		a.TelegramChats.Fail(chatKey(chatID)) // count reports actually filed
	}
	a.Store.LogAudit(ctx, nil, "TELEGRAM_PUBLISH", "reports", &id, "", d.Title, a.clientIP(r), r.UserAgent())
	// The phrase check stood in for the moderation queue, so the report is
	// public now and the map must hear about it.
	a.notifyMap("telegram_publish")
	rep.ID = id
	rep.CategoryName = cat.Name
	a.BroadcastReport(rep)

	a.telegramReply(r, chatID, "Laporan terkirim dan sudah tampil di peta. "+
		"Petugas tetap bisa meninjau atau menurunkan laporan ini. Ketik /lapor untuk membuat laporan lain.")
	return &id, "ingested"
}

// telegramDraftExpired reports whether a draft was abandoned.
func telegramDraftExpired(d *store.TelegramDraft) bool {
	if d == nil || strings.TrimSpace(d.UpdatedAt) == "" {
		return false
	}
	t, err := time.Parse("2006-01-02 15:04:05", strings.TrimSpace(d.UpdatedAt))
	if err != nil {
		return false
	}
	return time.Since(t) > tgDraftTTL
}

// discardTelegramPhoto removes a photo that belonged to a draft which was
// cancelled or abandoned, so it is not left in the upload directory.
func (a *App) discardTelegramPhoto(photoPath string) {
	if photoPath == "" {
		return
	}
	upload.DeleteIfExists(a.Cfg.UploadDir, photoPath)
}

func telegramIsSkip(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "lewati", "skip", "-":
		return true
	}
	return false
}

func telegramIsYes(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ya", "iya", "yes", "ok", "kirim":
		return true
	}
	return false
}

func telegramIsNo(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "batal", "tidak", "no", "cancel":
		return true
	}
	return false
}

var errTelegramPhotoSkipped = errors.New("telegram photo skipped")

// telegramPhoto downloads and re-encodes the message's image. It also returns
// the original bytes so the caller can read the GPS tag before it is dropped.
func (a *App) telegramPhoto(r *http.Request, msg *telegram.Message) (string, []byte, error) {
	if a.Telegram == nil || !a.Telegram.Enabled() {
		return "", nil, errTelegramPhotoSkipped
	}
	ctx, cancel := contextWithTimeout(r, 25*time.Second)
	defer cancel()

	var fileID string
	if len(msg.Photo) > 0 {
		// Telegram sends ascending sizes; the last is the largest.
		fileID = msg.Photo[len(msg.Photo)-1].FileID
	} else if msg.Document != nil {
		if !strings.HasPrefix(msg.Document.MimeType, "image/") {
			return "", nil, errTelegramPhotoSkipped
		}
		fileID = msg.Document.FileID
	} else {
		return "", nil, errTelegramPhotoSkipped
	}
	if fileID == "" {
		return "", nil, errTelegramPhotoSkipped
	}

	path, size, err := a.Telegram.FilePath(ctx, fileID)
	if err != nil {
		return "", nil, err
	}
	if size > tgMaxPhoto {
		return "", nil, errTelegramPhotoSkipped
	}
	raw, err := a.Telegram.Download(ctx, path, tgMaxPhoto)
	if err != nil {
		return "", nil, err
	}
	// SaveImageBytes sniffs the content type, decodes it, and writes a freshly
	// encoded file — a polyglot or a renamed executable cannot survive. The
	// original bytes go back to the caller only so the GPS tag can be read
	// before they are discarded; the stored file never contains them.
	rel, err := upload.SaveImageBytes(raw, a.Cfg.UploadDir)
	if err != nil {
		return "", nil, err
	}
	return rel, raw, nil
}

// splitTelegramBody takes the first line as the title and the rest as the
// description. A single-line message becomes the title with an empty body.
func splitTelegramBody(body string) (title, desc string) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.SplitN(body, "\n", 2)
	title = strings.TrimSpace(lines[0])
	// Strip a leading hashtag so "#kebakaran Pasar" titles read as "Pasar".
	title = strings.TrimSpace(strings.TrimPrefix(title, "#"))
	if len(lines) > 1 {
		desc = strings.TrimSpace(lines[1])
	}
	return title, desc
}

// clampRunes truncates on rune boundaries so multi-byte text is not corrupted.
func clampRunes(s string, max int) string {
	if len([]rune(s)) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max]))
}

func telegramDisplayName(msg *telegram.Message) string {
	if msg.From == nil {
		return ""
	}
	name := strings.TrimSpace(msg.From.FirstName)
	if name == "" {
		name = msg.From.Username
	}
	return clampRunes(name, 100)
}

// telegramContact keeps a usable handle without storing a phone number: the
// bot never receives one unless the citizen shares their own contact card.
func telegramContact(msg *telegram.Message) string {
	if msg.From == nil {
		return ""
	}
	if msg.From.Username != "" {
		return clampRunes("@"+msg.From.Username, 100)
	}
	return clampRunes("telegram:"+strconv.FormatInt(msg.From.ID, 10), 100)
}

// telegramCommand answers /start, /help and /status. It reports whether the
// answer reached the chat.
func (a *App) telegramCommand(r *http.Request, msg *telegram.Message) bool {
	cmd := strings.ToLower(strings.Fields(strings.TrimSpace(msg.Text))[0])
	cmd = strings.SplitN(cmd, "@", 2)[0]

	switch cmd {
	case "/about":
		return a.telegramReply(r, msg.Chat.ID,
			"Komodos — peta laporan warga untuk Kutai Kartanegara.\n\n"+
				"Bot ini menerima laporan kejadian. Laporan tampil di peta setelah pengirim "+
				"mengetik ulang frasa Latin yang ditampilkan. Petugas tetap bisa menurunkan laporan.\n\n"+
				"Ketik /lapor untuk membuat laporan, /status untuk melihat antrean, "+
				"/batal untuk membuang laporan yang sedang diisi.")
	case "/start", "/help", "/lapor", "lapor":
		return a.telegramReplyKeyboard(r, msg.Chat.ID,
			"Bot laporan Komodos.\n\n"+
				"Ikuti tombol yang muncul di setiap langkah:\n"+
				"1. Kirim pin lokasi, atau langsung kirim foto yang diambil dengan GPS aktif.\n"+
				"2. Ketuk kategori.\n"+
				"3. Ketik judul, lalu kronologinya di baris berikutnya.\n"+
				"4. Kirim satu foto, atau ketuk LEWATI.\n"+
				"5. Ketik ulang frasa Latin yang ditampilkan — laporan langsung tampil di peta.\n\n"+
				"Salah ketik menampilkan frasa baru. Ketik BATAL kapan saja untuk membuang.",
			[][]string{{"LAPOR"}})
	case "/status":
		n, _ := a.Store.PendingReportCount(r.Context())
		return a.telegramReply(r, msg.Chat.ID,
			"Antrean moderasi saat ini: "+strconv.Itoa(n)+" laporan menunggu verifikasi.")
	default:
		return a.telegramReplyKeyboard(r, msg.Chat.ID, "Perintah tidak dikenal. Ketuk tombol untuk mulai.",
			[][]string{{"LAPOR"}})
	}
}

// ---------- admin console ----------

// AdminTelegramGet renders the Telegram ops console.
func (a *App) AdminTelegramGet(w http.ResponseWriter, r *http.Request) {
	d := a.base(r, "Telegram")
	d["ActiveNav"] = "telegram"
	d["BotConfigured"] = a.Telegram != nil && a.Telegram.Enabled()
	d["WebhookSecretSet"] = a.Cfg.TelegramWebhookSecret != ""
	d["WebhookURL"] = a.Cfg.WebhookURL()
	d["Settings"] = map[string]string{
		"enabled":     a.Store.GetSetting(r.Context(), store.SettingTelegramEnabled),
		"allowed":     a.Store.GetSetting(r.Context(), store.SettingTelegramAllowedChats),
		"default_cat": a.Store.GetSetting(r.Context(), store.SettingTelegramDefaultCatID),
	}
	d["MaskedToken"] = maskSecret(a.Cfg.TelegramBotToken)
	d["MaskedSecret"] = maskSecret(a.Cfg.TelegramWebhookSecret)

	cats, _ := a.Store.ListCategories(r.Context(), true)
	d["Categories"] = cats
	if list, err := a.Store.RecentTelegramUpdates(r.Context(), 40); err == nil {
		d["Updates"] = list
	}
	if st, err := a.Store.TelegramIngestStats(r.Context()); err == nil {
		d["Stats"] = st
	}

	// Live bot/webhook state, if a token exists.
	if a.Telegram != nil && a.Telegram.Enabled() {
		ctx, cancel := contextWithTimeout(r, 8*time.Second)
		defer cancel()
		if me, err := a.Telegram.GetMe(ctx); err == nil {
			d["BotInfo"] = me
		} else {
			d["BotError"] = err.Error()
		}
		if info, err := a.Telegram.GetWebhookInfo(ctx); err == nil {
			d["WebhookInfo"] = info
		}
	}
	a.render(w, "page_admin_telegram.html", d)
}

// AdminTelegramSave stores the non-secret ingest policy.
func (a *App) AdminTelegramSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	ctx := r.Context()

	enabled := "0"
	if r.FormValue("enabled") == "1" {
		enabled = "1"
	}
	allowed := normalizeChatList(r.FormValue("allowed_chats"))
	defCat := strings.TrimSpace(r.FormValue("default_category_id"))

	// Reject a non-numeric allowlist entry instead of silently ignoring it: a
	// typo here is the difference between "bot silent" and "bot open".
	for _, part := range strings.Split(allowed, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, err := strconv.ParseInt(part, 10, 64); err != nil {
			a.Auth.SetFlash(r, "error", "Chat ID tidak valid: "+part+" (harus angka).")
			http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
			return
		}
	}
	if defCat != "" {
		id, err := strconv.ParseInt(defCat, 10, 64)
		if err != nil {
			a.Auth.SetFlash(r, "error", "Kategori default tidak valid.")
			http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
			return
		}
		if cat, _ := a.Store.GetCategory(ctx, id); cat == nil {
			a.Auth.SetFlash(r, "error", "Kategori default tidak ditemukan.")
			http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
			return
		}
	}

	if enabled == "1" && allowed == "" {
		a.Auth.SetFlash(r, "error", "Isi minimal satu Chat ID sebelum mengaktifkan ingest.")
		http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
		return
	}

	_ = a.Store.SetSetting(ctx, store.SettingTelegramEnabled, enabled)
	_ = a.Store.SetSetting(ctx, store.SettingTelegramAllowedChats, allowed)
	_ = a.Store.SetSetting(ctx, store.SettingTelegramDefaultCatID, defCat)

	uid := a.Auth.UserID(r)
	a.Store.LogAudit(ctx, &uid, "TELEGRAM_SETTINGS", "settings", nil,
		"", "enabled="+enabled+" chats="+strconv.Itoa(len(strings.Split(allowed, ","))), a.clientIP(r), r.UserAgent())
	a.Auth.SetFlash(r, "success", "Pengaturan Telegram disimpan.")
	http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
}

// AdminTelegramWebhook registers or removes the webhook.
func (a *App) AdminTelegramWebhook(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	uid := a.Auth.UserID(r)
	ctx, cancel := contextWithTimeout(r, 15*time.Second)
	defer cancel()

	if a.Telegram == nil || !a.Telegram.Enabled() {
		a.Auth.SetFlash(r, "error", "TELEGRAM_BOT_TOKEN belum diset di environment.")
		http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
		return
	}
	if a.Cfg.TelegramWebhookSecret == "" {
		a.Auth.SetFlash(r, "error", "TELEGRAM_WEBHOOK_SECRET belum diset — webhook akan menolak semua request.")
		http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
		return
	}

	switch r.FormValue("action") {
	case "delete":
		if err := a.Telegram.DeleteWebhook(ctx); err != nil {
			a.Auth.SetFlash(r, "error", "Gagal menghapus webhook: "+err.Error())
		} else {
			a.Store.LogAudit(ctx, &uid, "TELEGRAM_WEBHOOK_DELETE", "telegram", nil, "", "", a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Webhook dihapus.")
		}
	default:
		url := a.Cfg.WebhookURL()
		if !strings.HasPrefix(url, "https://") {
			a.Auth.SetFlash(r, "error", "Webhook wajib HTTPS. Set APP_URL atau TELEGRAM_WEBHOOK_URL ke URL publik HTTPS.")
			http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
			return
		}
		if err := a.Telegram.SetWebhook(ctx, url, a.Cfg.TelegramWebhookSecret); err != nil {
			a.Auth.SetFlash(r, "error", "Gagal mendaftarkan webhook: "+err.Error())
		} else {
			_ = a.Store.SetSetting(ctx, store.SettingTelegramLastWebhookAt, time.Now().Format("2006-01-02 15:04:05"))
			a.Store.LogAudit(ctx, &uid, "TELEGRAM_WEBHOOK_SET", "telegram", nil, "", url, a.clientIP(r), r.UserAgent())
			a.Auth.SetFlash(r, "success", "Webhook terdaftar: "+url)
		}
	}
	http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
}

// AdminTelegramTest sends a self-check message to one chat from the allowlist.
func (a *App) AdminTelegramTest(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	ctx, cancel := contextWithTimeout(r, 10*time.Second)
	defer cancel()

	chatID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("chat_id")), 10, 64)
	if err != nil {
		a.Auth.SetFlash(r, "error", "Chat ID tidak valid.")
		http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
		return
	}
	if a.Telegram == nil || !a.Telegram.Enabled() {
		a.Auth.SetFlash(r, "error", "TELEGRAM_BOT_TOKEN belum diset.")
		http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
		return
	}
	// Only message chats the operator has already approved, so this button can
	// never be used to send arbitrary text to an arbitrary Telegram user.
	if !a.telegramChatAllowed(r, chatID) {
		a.Auth.SetFlash(r, "error", "Chat ID tidak ada di allowlist.")
		http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
		return
	}
	if err := a.Telegram.SendMessage(ctx, chatID, "Tes koneksi dari panel Komodos. Bot aktif."); err != nil {
		a.Auth.SetFlash(r, "error", "Gagal mengirim: "+err.Error())
	} else {
		a.Auth.SetFlash(r, "success", "Pesan tes terkirim.")
	}
	http.Redirect(w, r, "/admin/telegram", http.StatusSeeOther)
}

// ---------- helpers ----------

// maskSecret renders only the last 4 characters so an operator can tell which
// key is loaded without the value ever reaching a template or the DOM.
func maskSecret(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return strings.Repeat("•", len(s))
	}
	return strings.Repeat("•", 8) + s[len(s)-4:]
}

// normalizeChatList trims, de-duplicates and re-joins a chat allowlist.
func normalizeChatList(raw string) string {
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(c rune) bool {
		return c == ',' || c == ';' || unicode.IsSpace(c)
	}) {
		part = strings.TrimSpace(part)
		if part == "" || seen[part] {
			continue
		}
		seen[part] = true
		out = append(out, part)
	}
	return strings.Join(out, ",")
}

// contextWithTimeout derives a bounded context from the request.
func contextWithTimeout(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}
