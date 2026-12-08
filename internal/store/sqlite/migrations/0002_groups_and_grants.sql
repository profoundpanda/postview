create table groups (
  id          text primary key,
  name        text not null unique collate nocase,
  description text not null default '',
  created_at  text not null
);

create table group_members (
  group_id text not null references groups(id) on delete cascade,
  user_id  text not null references users(id) on delete cascade,
  primary key (group_id, user_id)
);
create index group_members_user on group_members(user_id);

-- Grants add access on top of an artifact's level. subject_id is a user or a
-- group ID; deleting a group deletes its grants in the same transaction.
create table artifact_grants (
  artifact_id  text not null references artifacts(id) on delete cascade,
  subject_type text not null check (subject_type in ('user', 'group')),
  subject_id   text not null,
  role         text not null check (role in ('view', 'write')),
  primary key (artifact_id, subject_type, subject_id)
);
create index artifact_grants_subject on artifact_grants(subject_type, subject_id);
