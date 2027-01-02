-- name: PublicMenuOfSlug :one
-- The restaurant whose current address is slug, with the document its public
-- menu points to. Read as app_public, whose policy shows no other snapshot.
SELECT r.status, s.document, s.sha256
FROM restaurants r
JOIN public_menus m ON m.restaurant_id = r.id
JOIN public_snapshots s ON s.id = m.snapshot_id AND s.restaurant_id = m.restaurant_id
WHERE r.slug = $1;

-- name: PublicMenuStamp :one
-- What PublicMenuOfSlug would say, without the document: enough to tell whether
-- a held answer is still the answer.
SELECT r.status, s.sha256
FROM restaurants r
JOIN public_menus m ON m.restaurant_id = r.id
JOIN public_snapshots s ON s.id = m.snapshot_id AND s.restaurant_id = m.restaurant_id
WHERE r.slug = $1;

-- name: PublicPageOfSlug :one
-- What the first page of a restaurant host shows: PublicMenuOfSlug and whether
-- search engines may list the menu.
SELECT r.status, r.listed_in_search, s.document
FROM restaurants r
JOIN public_menus m ON m.restaurant_id = r.id
JOIN public_snapshots s ON s.id = m.snapshot_id AND s.restaurant_id = m.restaurant_id
WHERE r.slug = $1;
