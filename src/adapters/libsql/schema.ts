export const SCHEMA: readonly string[] = [
  `CREATE TABLE IF NOT EXISTS media (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    public_id INTEGER,
    key TEXT NOT NULL UNIQUE,
    kind TEXT NOT NULL,
    format TEXT,
    title TEXT NOT NULL,
    original_title TEXT,
    year INTEGER,
    poster TEXT,
    poster_original TEXT,
    banner TEXT,
    banner_original TEXT,
    description TEXT,
    age_rating TEXT,
    status TEXT NOT NULL,
    rating REAL,
    votes INTEGER,
    release_date TEXT,
    genres TEXT NOT NULL DEFAULT '[]',
    countries TEXT NOT NULL DEFAULT '[]',
    tags TEXT NOT NULL DEFAULT '[]',
    aliases TEXT NOT NULL DEFAULT '[]',
    runtime INTEGER,
    external_ids TEXT NOT NULL DEFAULT '{}',
    ratings TEXT NOT NULL DEFAULT '[]',
    visible INTEGER NOT NULL DEFAULT 0,
    detail_at INTEGER,
    last_player_at INTEGER,
    last_episode INTEGER,
    first_episode INTEGER,
    franchise_key TEXT,
    next_episode_at INTEGER,
    next_episode INTEGER,
    title_en TEXT,
    title_uk TEXT,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
  )`,
  `CREATE UNIQUE INDEX IF NOT EXISTS idx_media_public_id ON media(public_id)`,
  `CREATE INDEX IF NOT EXISTS idx_media_visible ON media(visible, created_at DESC)`,
  `CREATE TABLE IF NOT EXISTS media_external (
    media_id INTEGER NOT NULL,
    provider TEXT NOT NULL,
    external_id TEXT NOT NULL,
    PRIMARY KEY (media_id, provider)
  )`,
  `CREATE INDEX IF NOT EXISTS idx_external_lookup ON media_external(provider, external_id)`,
  `CREATE TABLE IF NOT EXISTS media_rating (
    media_id INTEGER NOT NULL,
    source TEXT NOT NULL,
    value REAL NOT NULL,
    votes INTEGER NOT NULL,
    PRIMARY KEY (media_id, source)
  )`,
  `CREATE TABLE IF NOT EXISTS media_source (
    media_id INTEGER NOT NULL,
    provider TEXT NOT NULL,
    translation TEXT NOT NULL,
    url TEXT NOT NULL,
    season INTEGER,
    episode INTEGER,
    added_at INTEGER NOT NULL,
    PRIMARY KEY (media_id, provider, translation, url)
  )`,
  `CREATE INDEX IF NOT EXISTS idx_source_added ON media_source(added_at DESC)`,
  `CREATE INDEX IF NOT EXISTS idx_source_media_episode ON media_source(media_id, episode)`,
  `CREATE TABLE IF NOT EXISTS media_character (
    media_id INTEGER NOT NULL,
    character_id INTEGER NOT NULL,
    name TEXT NOT NULL,
    russian TEXT,
    image TEXT NOT NULL,
    image_original TEXT,
    role TEXT NOT NULL,
    seiyuu TEXT,
    va_image TEXT,
    va_image_original TEXT,
    PRIMARY KEY (media_id, character_id)
  )`,
  `CREATE TABLE IF NOT EXISTS media_episode_image (
    media_id INTEGER NOT NULL,
    season INTEGER NOT NULL DEFAULT 0,
    episode INTEGER NOT NULL,
    url TEXT NOT NULL,
    url_original TEXT NOT NULL,
    PRIMARY KEY (media_id, season, episode)
  )`,
  `CREATE TABLE IF NOT EXISTS franchise (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    key TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL
  )`,
  `CREATE TABLE IF NOT EXISTS franchise_entry (
    franchise_id INTEGER NOT NULL,
    position INTEGER NOT NULL,
    title TEXT NOT NULL,
    year INTEGER,
    poster TEXT,
    poster_original TEXT,
    relation TEXT,
    external_provider TEXT NOT NULL,
    external_id TEXT NOT NULL,
    media_id INTEGER,
    PRIMARY KEY (franchise_id, position)
  )`,
  `CREATE INDEX IF NOT EXISTS idx_franchise_media ON franchise_entry(media_id)`,
  `CREATE TABLE IF NOT EXISTS media_signal (
    media_id INTEGER NOT NULL,
    source TEXT NOT NULL,
    position INTEGER NOT NULL,
    weight REAL NOT NULL,
    captured_at INTEGER NOT NULL,
    PRIMARY KEY (media_id, source)
  )`,
  `CREATE INDEX IF NOT EXISTS idx_signal_source ON media_signal(source, position)`,
  `CREATE TABLE IF NOT EXISTS media_feed (
    feed TEXT NOT NULL,
    position INTEGER NOT NULL,
    media_id INTEGER NOT NULL,
    generated_at INTEGER NOT NULL,
    PRIMARY KEY (feed, position)
  )`,
  `CREATE INDEX IF NOT EXISTS idx_feed_media ON media_feed(feed, media_id)`,
  `CREATE TABLE IF NOT EXISTS feed_meta (
    feed TEXT PRIMARY KEY,
    total INTEGER NOT NULL,
    generated_at INTEGER NOT NULL
  )`,
  `CREATE TABLE IF NOT EXISTS ingest_state (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at INTEGER NOT NULL
  )`,
  `CREATE TABLE IF NOT EXISTS collection (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    key TEXT NOT NULL UNIQUE,
    title_ru TEXT NOT NULL,
    title_uk TEXT NOT NULL,
    title_en TEXT NOT NULL,
    description_ru TEXT,
    description_uk TEXT,
    description_en TEXT,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
  )`,
  `CREATE TABLE IF NOT EXISTS collection_entry (
    collection_id INTEGER NOT NULL,
    media_id INTEGER NOT NULL,
    position INTEGER NOT NULL,
    PRIMARY KEY (collection_id, media_id)
  )`,
];
