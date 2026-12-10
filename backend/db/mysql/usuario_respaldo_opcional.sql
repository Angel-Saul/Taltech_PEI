-- =====================================================================
-- Usuario de solo lectura para respaldos (backend/scripts/respaldo.ps1).
-- Opcional. Ejecútalo como root después de cambiar la contraseña.
-- No modifica el esquema: solo crea un usuario con permisos de lectura.
--
-- sei_app (el usuario de la API) no tiene los permisos TRIGGER, SHOW VIEW ni EVENT
-- que mysqldump necesita para respaldar triggers y vistas. Por eso se usa un usuario
-- aparte, que tampoco puede modificar datos (mínimo privilegio).
--
-- Después agrega al backend\.env:
--   SEI_BACKUP_MYSQL_USER=pei_respaldo
--   SEI_BACKUP_MYSQL_PASSWORD=<la contraseña que pongas aquí>
-- =====================================================================

CREATE USER IF NOT EXISTS 'pei_respaldo'@'localhost' IDENTIFIED BY 'CAMBIA_ESTA_CONTRASEÑA';
CREATE USER IF NOT EXISTS 'pei_respaldo'@'127.0.0.1' IDENTIFIED BY 'CAMBIA_ESTA_CONTRASEÑA';

GRANT SELECT, SHOW VIEW, TRIGGER, EVENT, LOCK TABLES ON pei_db.* TO 'pei_respaldo'@'localhost';
GRANT SELECT, SHOW VIEW, TRIGGER, EVENT, LOCK TABLES ON pei_db.* TO 'pei_respaldo'@'127.0.0.1';
-- Procedimientos y funciones almacenadas (MySQL 8.0.20 o superior):
GRANT SHOW_ROUTINE ON *.* TO 'pei_respaldo'@'localhost';
GRANT SHOW_ROUTINE ON *.* TO 'pei_respaldo'@'127.0.0.1';

SHOW GRANTS FOR 'pei_respaldo'@'127.0.0.1';
