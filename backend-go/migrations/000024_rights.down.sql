-- Refuse to discard outstanding requests or deletion evidence.
CREATE TEMPORARY TABLE rights_empty_guard (n INT CHECK(n=0));
INSERT INTO rights_empty_guard SELECT EXISTS(SELECT 1 FROM rights_jobs) OR EXISTS(SELECT 1 FROM rights_tickets) OR EXISTS(SELECT 1 FROM rights_exports);
DROP TEMPORARY TABLE rights_empty_guard;
DROP TABLE rights_exports, rights_tickets, rights_jobs;
