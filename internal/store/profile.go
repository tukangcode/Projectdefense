package store

import "context"

// UpdateUserProfile saves the editable profile fields (display name and bio) for
// an account. Role, email, and password are deliberately out of scope here.
func (s *Store) UpdateUserProfile(ctx context.Context, id int64, fullName, bio string) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE users SET full_name = ?, bio = ?, updated_at = datetime('now')
		WHERE id = ?`, fullName, bio, id)
	return err
}

// SetUserAvatar stores (or clears, with "") the avatar path. Paths are
// relative to the uploads dir, exactly like report/special-area photos.
func (s *Store) SetUserAvatar(ctx context.Context, id int64, path string) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE users SET avatar_path = ?, updated_at = datetime('now')
		WHERE id = ?`, path, id)
	return err
}
