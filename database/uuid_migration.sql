-- A missing relationship must fail the NOT NULL constraint, never omit a row.
-- Retain rowids because the image and file APIs order by them.
INSERT INTO users(id,email,hash,token_hash,is_owner)
    SELECT uuid,email,hash,token_hash,id=1 FROM old_users;

INSERT INTO images(rowid,id,mime,width,height,size,sha256,created_at,public_name,user_id)
    SELECT i.rowid,i.id,i.mime,i.width,i.height,i.size,i.sha256,i.created_at,i.public_name,u.uuid
    FROM old_images i LEFT JOIN old_users u ON u.id=i.user_id;
INSERT INTO files(rowid,id,user_id,name,size,created_at)
    SELECT f.rowid,f.id,u.uuid,f.name,f.size,f.created_at
    FROM old_files f LEFT JOIN old_users u ON u.id=f.user_id;
INSERT INTO devices(id,name,digest,created_at,user_id)
    SELECT d.id,d.name,d.digest,d.created_at,u.uuid
    FROM old_devices d LEFT JOIN old_users u ON u.id=d.user_id;
INSERT INTO shares(id,image_id,digest,created_at,user_id)
    SELECT s.id,s.image_id,s.digest,s.created_at,u.uuid
    FROM old_shares s LEFT JOIN old_users u ON u.id=s.user_id;

DROP TABLE old_shares;
DROP TABLE old_devices;
DROP TABLE old_files;
DROP TABLE old_images;
DROP TABLE old_users;
