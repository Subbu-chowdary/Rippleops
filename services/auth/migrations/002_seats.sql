-- Multi-seat orgs + graph store key for distributive Relate dirs

ALTER TABLE orgs ADD COLUMN IF NOT EXISTS seat_limit INT NOT NULL DEFAULT 25;
ALTER TABLE orgs ADD COLUMN IF NOT EXISTS store_key TEXT;
ALTER TABLE orgs ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active';

UPDATE orgs SET store_key = id WHERE store_key IS NULL;
