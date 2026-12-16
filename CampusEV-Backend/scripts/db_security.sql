-- CampusEV 数据库最小权限（可重复执行）
-- 使用 root 账户：mysql -uroot -p < scripts/db_security.sql

CREATE DATABASE IF NOT EXISTS campus_ev CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

CREATE USER IF NOT EXISTS 'ev_app'@'localhost' IDENTIFIED BY 'EvApp@2026';
CREATE USER IF NOT EXISTS 'ev_app'@'127.0.0.1' IDENTIFIED BY 'EvApp@2026';
CREATE USER IF NOT EXISTS 'ev_migrator'@'localhost' IDENTIFIED BY 'EvMigrate@2026';
CREATE USER IF NOT EXISTS 'ev_migrator'@'127.0.0.1' IDENTIFIED BY 'EvMigrate@2026';

REVOKE ALL PRIVILEGES, GRANT OPTION FROM 'ev_app'@'localhost';
REVOKE ALL PRIVILEGES, GRANT OPTION FROM 'ev_app'@'127.0.0.1';
REVOKE ALL PRIVILEGES, GRANT OPTION FROM 'ev_migrator'@'localhost';
REVOKE ALL PRIVILEGES, GRANT OPTION FROM 'ev_migrator'@'127.0.0.1';

GRANT SELECT, INSERT, UPDATE, DELETE ON campus_ev.* TO 'ev_app'@'localhost';
GRANT SELECT, INSERT, UPDATE, DELETE ON campus_ev.* TO 'ev_app'@'127.0.0.1';

GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, DROP, REFERENCES ON campus_ev.* TO 'ev_migrator'@'localhost';
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, DROP, REFERENCES ON campus_ev.* TO 'ev_migrator'@'127.0.0.1';

FLUSH PRIVILEGES;