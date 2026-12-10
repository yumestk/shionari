CREATE TABLE appearance_preferences (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    blur INTEGER NOT NULL CHECK (blur BETWEEN 0 AND 100 AND blur % 5 = 0),
    brightness INTEGER NOT NULL CHECK (brightness BETWEEN 20 AND 100 AND brightness % 5 = 0),
    motion TEXT NOT NULL CHECK (motion IN ('system', 'on', 'off'))
) STRICT;
