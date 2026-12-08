-- Where a photo was taken ("Chania, Greece"), from the source's reverse
-- geocoding; empty when unknown.
ALTER TABLE images ADD COLUMN photo_location TEXT NOT NULL DEFAULT '';
-- Show where the photo was taken in the frame's overlay.
ALTER TABLE devices ADD COLUMN show_photo_location BOOLEAN NOT NULL DEFAULT 0;
