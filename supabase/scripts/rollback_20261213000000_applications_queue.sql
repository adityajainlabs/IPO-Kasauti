-- Rollback for supabase/migrations/20261213000000_applications_queue.sql. Haath se chalao.
--
-- Pehle API me QUEUE_ENABLED=false (sender band). queued/submitting rows hon to script rukti hai.
-- Jaan-boojh kar aage badhne ke liye usi session me pehle:  set ipo_kasauti.drop_queue = 'yes';
-- Tab queued rows "cancelled" ho jaati hain (NSE ko kabhi nahi gayi thi). submitting rows NSE par
-- ho sakti hain: woh "pending" banti hain (reconcile pakka karega). queued_for/sent_at/fail_code
-- mit jaate hain.
begin;

do $$
begin
    if exists (select 1 from public.applications where status in ('queued', 'submitting'))
       and coalesce(current_setting('ipo_kasauti.drop_queue', true), '') <> 'yes' then
        raise exception 'queued/submitting applications hain; QUEUE_ENABLED=false karke set ipo_kasauti.drop_queue = ''yes''';
    end if;
end $$;

update public.applications set status = 'cancelled', updated_at = now() where status = 'queued';
update public.applications set status = 'pending', updated_at = now() where status = 'submitting';

drop policy ipo_app_select on public.nse_holidays;
revoke select on public.nse_holidays from ipo_app;

drop index public.applications_queued_idx;
drop index public.applications_pending_sent_idx;
drop index public.applications_one_active_per_user_ipo;
drop index public.applications_one_active_per_pan_ipo;
create unique index applications_one_active_per_user_ipo
    on public.applications (user_id, ipo_id) where status in ('pending', 'submitted') and not dry_run;
create unique index applications_one_active_per_pan_ipo
    on public.applications (pan_hmac, ipo_id) where status in ('pending', 'submitted') and not dry_run;

alter table public.applications drop constraint applications_queued_for_check;
alter table public.applications drop constraint applications_status_check;
alter table public.applications add constraint applications_status_check
    check (status in ('pending', 'submitted', 'failed', 'cancelled'));
alter table public.applications
    drop column queued_for,
    drop column sent_at,
    drop column fail_code;

do $$
begin
    if to_regclass('supabase_migrations.schema_migrations') is not null then
        delete from supabase_migrations.schema_migrations where version = '20261213000000';
    end if;
end $$;

commit;

notify pgrst, 'reload schema';
