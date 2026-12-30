ALTER TABLE notifications ADD COLUMN question_id INTEGER REFERENCES questions(id) ON DELETE CASCADE;
ALTER TABLE notifications ADD COLUMN reply_from INTEGER;
CREATE UNIQUE INDEX question_alert ON notifications(question_id) WHERE question_id IS NOT NULL;
CREATE INDEX unread_question_alerts ON notifications(user_id) WHERE question_id IS NOT NULL AND read_at IS NULL;

-- One inbox entry per question. A fresh ID keeps it at the top and prevents
-- a delayed read of an older alert from clearing a newer reply.
CREATE TRIGGER question_reply_notice AFTER INSERT ON questions
WHEN NEW.parent IS NOT NULL
BEGIN
  INSERT OR REPLACE INTO notifications(user_id,kind,message,question_id,reply_from)
    SELECT q.author,'question_reply','你的问题「'||q.title||'」有新回复',q.id,
           COALESCE(n.reply_from,NEW.id)
    FROM questions q LEFT JOIN notifications n ON n.question_id=q.id AND n.read_at IS NULL
    WHERE q.id=NEW.parent AND q.author<>NEW.author;
END;

-- If all replies in this batch are withdrawn, drop its reminder too.
CREATE TRIGGER withdraw_question_notice AFTER DELETE ON questions
WHEN OLD.parent IS NOT NULL
BEGIN
  DELETE FROM notifications WHERE question_id=OLD.parent AND OLD.id>=reply_from
    AND NOT EXISTS (SELECT 1 FROM questions r WHERE r.parent=OLD.parent
                    AND r.id>=notifications.reply_from AND r.author<>notifications.user_id);
END;
