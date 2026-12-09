-- Organizers choose whether friends (people they're connected with) see their
-- group under "Friends' groups" while it's getting ready. On by default, as
-- before this switch existed.

-- +goose Up
ALTER TABLE money_groups ADD COLUMN friends_can_see BOOLEAN NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE money_groups DROP COLUMN IF EXISTS friends_can_see;
