-- kcd:statement
CREATE TRIGGER incident_created AFTER INSERT ON reports BEGIN
    INSERT INTO incident_events(ticket,report_id,kind,status,public,priority)
    VALUES(NEW.id,NEW.id,CASE WHEN NEW.status='belum_diverifikasi' THEN 'submitted' ELSE 'published' END,
           NEW.status,NEW.status!='belum_diverifikasi',NEW.priority);
END;
-- kcd:statement
CREATE TRIGGER incident_changed AFTER UPDATE OF status,priority ON reports
WHEN OLD.status!=NEW.status OR OLD.priority!=NEW.priority OR
     (NEW.status!='belum_diverifikasi' AND
     (OLD.title!=NEW.title OR OLD.description IS NOT NEW.description OR OLD.region!=NEW.region OR
      OLD.location_name IS NOT NEW.location_name OR OLD.latitude IS NOT NEW.latitude OR
      OLD.longitude IS NOT NEW.longitude OR OLD.category_id!=NEW.category_id OR
      OLD.incident_time!=NEW.incident_time OR OLD.photo_path IS NOT NEW.photo_path))
BEGIN
    DELETE FROM notifications WHERE personal=0 AND NEW.status='belum_diverifikasi'
        AND event_id IN (SELECT id FROM incident_events WHERE report_id=NEW.id);
    UPDATE incident_events SET public=0 WHERE report_id=NEW.id AND NEW.status='belum_diverifikasi';
    INSERT INTO incident_events(ticket,report_id,kind,status,public,priority)
    VALUES(NEW.id,NEW.id,CASE WHEN NEW.status='belum_diverifikasi' THEN 'review'
           WHEN OLD.status='belum_diverifikasi' THEN 'published'
           WHEN OLD.status!=NEW.status THEN 'status' ELSE 'edited' END,
           NEW.status,NEW.status!='belum_diverifikasi',NEW.priority);
END;
-- kcd:statement
CREATE TRIGGER incident_deliver AFTER INSERT ON incident_events BEGIN
    INSERT INTO notifications(user_id,event_id,personal)
    SELECT u.id,NEW.id,1 FROM users u
    WHERE u.id=coalesce(NEW.receipt_user,(SELECT created_by FROM reports WHERE id=NEW.report_id))
        AND NEW.kind NOT IN ('baseline','submitted','reply');

    INSERT INTO notifications(user_id,event_id,personal,deliver_at)
    SELECT p.user_id,NEW.id,0,
        CASE WHEN p.frequency='daily' THEN datetime('now','+1 hour','start of day','+23 hours')
             ELSE datetime('now') END
    FROM reports r JOIN alert_preferences p ON p.frequency!='off'
    JOIN users u ON u.id=p.user_id AND u.is_active=1
    WHERE NEW.public=1 AND r.id=NEW.report_id AND r.status!='belum_diverifikasi'
        AND p.user_id IS NOT r.created_by AND NEW.priority>=p.minimum
        AND (p.region='' OR p.region=r.region)
        AND (p.category_id=0 OR p.category_id=r.category_id)
        AND (p.updates=1 OR NEW.kind='published')
        AND NOT (NEW.kind='published' AND NEW.status='selesai');
END;
