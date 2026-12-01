-- Whether people outside a closed group (family) see your photos: null is
-- the group's open, so family keeps photos in the family even after joining
-- the public, and public shares them. In an open group (public) off means
-- only you see them. ("Include my photos")
alter table users add column photos integer;
