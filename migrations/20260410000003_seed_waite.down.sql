DELETE FROM cards WHERE deck_id = (SELECT id FROM decks WHERE slug = 'rider-waite-smith');
DELETE FROM decks WHERE slug = 'rider-waite-smith';
DELETE FROM spreads WHERE slug IN ('single-card', 'three-card', 'career-four-elements', 'love-pyramid', 'celtic-cross');
