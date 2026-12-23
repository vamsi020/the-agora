BEGIN;

REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA town FROM agora_api, agora_worker;
REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA self FROM agora_api, agora_worker;
REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA town FROM agora_api, agora_worker;
REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA self FROM agora_api, agora_worker;
REVOKE ALL PRIVILEGES ON SCHEMA town, self FROM agora_api, agora_worker;

DROP TABLE IF EXISTS town.weekly_themes;
DROP TABLE IF EXISTS town.weekly_snapshots;
DROP TABLE IF EXISTS self.aggregation_runs;
DROP TABLE IF EXISTS self.weekly_rate_limits;
DROP TABLE IF EXISTS self.sessions;
DROP TABLE IF EXISTS self.submissions;

DROP SCHEMA IF EXISTS town;
DROP SCHEMA IF EXISTS self;

COMMIT;
