-- Where a photo was taken, as GPS coordinates from the source; NULL when
-- unknown. Encoded in the location QR code.
ALTER TABLE images ADD COLUMN photo_latitude REAL;
ALTER TABLE images ADD COLUMN photo_longitude REAL;
-- Show a QR code in the overlay that opens where the photo was taken.
ALTER TABLE devices ADD COLUMN show_location_qr BOOLEAN NOT NULL DEFAULT 0;
