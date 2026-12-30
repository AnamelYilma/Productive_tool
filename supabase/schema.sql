-- Supabase (PostgreSQL) schema mirroring local SQLite offline-first store.
-- Single-user personal app with Row Level Security (RLS) enabled.
-- Run this in Supabase SQL Editor when ready to enable cloud sync.

create extension if not exists "pgcrypto";

create table if not exists public.tasks (
    id uuid primary key,
    user_id uuid not null references auth.users(id) on delete cascade,
    title text not null check (char_length(trim(title)) > 0),
    note text not null default '',
    date_type text not null check (date_type in ('specific', 'deadline', 'range')) default 'specific',
    start_date date, -- nullable for undated inbox/backlog tasks
    end_date date,
    done boolean not null default false,
    completed_at timestamptz,
    priority text not null check (priority in ('low', 'medium', 'high')) default 'medium',
    recurrence text not null check (recurrence in ('none', 'daily', 'weekly', 'monthly', 'yearly')) default 'none',
    reminder_at timestamptz,
    reminder_sent boolean not null default false,
    sort_order integer not null default 0,
    parent_recur_id uuid,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    deleted_at timestamptz
);

create table if not exists public.lists (
    id uuid primary key,
    user_id uuid not null references auth.users(id) on delete cascade,
    name text not null check (char_length(trim(name)) > 0),
    sort_order integer not null default 0,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    deleted_at timestamptz
);

create index if not exists idx_lists_user_updated on public.lists (user_id, updated_at);

-- Optional user list a task belongs to
alter table public.tasks add column if not exists list_id uuid references public.lists(id) on delete set null;

create index if not exists idx_tasks_user_updated on public.tasks (user_id, updated_at);
create index if not exists idx_tasks_user_dates on public.tasks (user_id, start_date, end_date) where deleted_at is null;

create table if not exists public.subtasks (
    id uuid primary key,
    user_id uuid not null references auth.users(id) on delete cascade,
    task_id uuid not null references public.tasks(id) on delete cascade,
    title text not null check (char_length(trim(title)) > 0),
    done boolean not null default false,
    sort_order integer not null default 0,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    deleted_at timestamptz
);

create index if not exists idx_subtasks_task_id on public.subtasks (task_id) where deleted_at is null;
create index if not exists idx_subtasks_user_updated on public.subtasks (user_id, updated_at);

create table if not exists public.user_settings (
    user_id uuid primary key references auth.users(id) on delete cascade,
    calendar_system text not null default 'gregorian' check (calendar_system in ('gregorian', 'ethiopian')),
    show_secondary_calendar boolean not null default true,
    week_starts_on integer not null default 1 check (week_starts_on in (0, 1)),
    theme text not null default 'light' check (theme in ('light', 'dark', 'system')),
    updated_at timestamptz not null default now()
);

-- Keep updated_at current on every update
create or replace function public.set_updated_at()
returns trigger
language plpgsql
as $$
begin
    new.updated_at = now();
    return new;
end;
$$;

drop trigger if exists trg_tasks_updated_at on public.tasks;
create trigger trg_tasks_updated_at
before update on public.tasks
for each row execute function public.set_updated_at();

drop trigger if exists trg_subtasks_updated_at on public.subtasks;
create trigger trg_subtasks_updated_at
before update on public.subtasks
for each row execute function public.set_updated_at();

drop trigger if exists trg_lists_updated_at on public.lists;
create trigger trg_lists_updated_at
before update on public.lists
for each row execute function public.set_updated_at();

drop trigger if exists trg_user_settings_updated_at on public.user_settings;
create trigger trg_user_settings_updated_at
before update on public.user_settings
for each row execute function public.set_updated_at();

-- Row Level Security: only the authenticated owner can access their rows
alter table public.tasks enable row level security;
alter table public.subtasks enable row level security;
alter table public.lists enable row level security;
alter table public.user_settings enable row level security;

create policy "Users manage own tasks"
    on public.tasks
    for all
    using (auth.uid() = user_id)
    with check (auth.uid() = user_id);

create policy "Users manage own subtasks"
    on public.subtasks
    for all
    using (auth.uid() = user_id)
    with check (auth.uid() = user_id);

create policy "Users manage own lists"
    on public.lists
    for all
    using (auth.uid() = user_id)
    with check (auth.uid() = user_id);

create policy "Users manage own settings"
    on public.user_settings
    for all
    using (auth.uid() = user_id)
    with check (auth.uid() = user_id);
