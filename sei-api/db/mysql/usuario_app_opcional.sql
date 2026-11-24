-- =====================================================================
-- OPCIONAL · Usuario de MySQL con privilegios mínimos para el backend
-- No modifica el esquema: solo crea un usuario y le da permisos sobre pei_db.
-- Recomendado para no usar root desde la aplicación.
--
-- 1. Cambia 'CAMBIA_ESTA_CONTRASEÑA' por una contraseña segura.
-- 2. Ejecuta este script como root (Workbench o: mysql -u root -p -P 40343 < usuario_app_opcional.sql).
-- 3. Pon el mismo usuario y contraseña en tu archivo .env (MYSQL_USER y MYSQL_PASSWORD).
-- =====================================================================

CREATE USER IF NOT EXISTS 'sei_app'@'localhost'  IDENTIFIED BY 'CAMBIA_ESTA_CONTRASEÑA';
CREATE USER IF NOT EXISTS 'sei_app'@'127.0.0.1'  IDENTIFIED BY 'CAMBIA_ESTA_CONTRASEÑA';

-- Solo lectura y escritura de datos. Sin DROP, ALTER, CREATE ni GRANT.
GRANT SELECT, INSERT, UPDATE, DELETE ON pei_db.* TO 'sei_app'@'localhost';
GRANT SELECT, INSERT, UPDATE, DELETE ON pei_db.* TO 'sei_app'@'127.0.0.1';

-- Verificación
SHOW GRANTS FOR 'sei_app'@'127.0.0.1';
