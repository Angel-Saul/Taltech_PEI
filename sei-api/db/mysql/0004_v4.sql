-- =====================================================================
-- pei_db · Migración 0004: v3 → v4
-- Se aplica SOBRE la base restaurada con pei_db_corregida_v3.sql.
-- No borra tablas ni datos de negocio. Conserva los datos de demostración.
--
-- Ejecutar con el cliente mysql (usa DELIMITER):
--   mysql -u root -p pei_db < 0004_v4.sql
-- o en Workbench: File → Open SQL Script → Execute (rayo).
--
-- Cambios (ver documento "PEI: diagnóstico y arquitectura híbrida"):
--   D1  Roles: organizador → coordinador, evaluador → docente (mismos IDs)
--   D2  proyectos.registrar pasa del estudiante al coordinador
--   D3  Evaluación de fase final solo para proyectos preseleccionados (RN-02)
--   D4  Ponderación total de la rúbrica exactamente 100 (RN-06)
--   D5  Permisos adicionales por usuario: usuario_permisos (RN-10)
--   D6  Foto de perfil: usuarios.foto_url
--   Auditoría: bitacora pasa a funcionar como outbox hacia MongoDB
--   Control de versiones del esquema: schema_migraciones
--
-- Si el script se ejecuta dos veces, se detiene en el paso 0 sin cambiar nada.
-- =====================================================================

USE `pei_db`;
SET NAMES utf8mb4;

-- ---------------------------------------------------------------------
-- 0. Control de versiones: detiene el script si 0004 ya se aplicó
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `schema_migraciones` (
  `version`     VARCHAR(50)  NOT NULL,
  `descripcion` VARCHAR(255) NOT NULL,
  `aplicada_en` DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO `schema_migraciones` (`version`, `descripcion`)
VALUES ('0003_v3', 'Esquema corregido v3 (línea base)');

-- Falla con "Duplicate entry '0004_v4'" si ya se aplicó: el cliente mysql se detiene aquí.


-- ---------------------------------------------------------------------
-- D1. Roles según RN-09 y el manual de usuario (los IDs no cambian)
-- ---------------------------------------------------------------------
UPDATE `roles`
   SET `nombre` = 'coordinador',
       `descripcion` = 'Gestiona eventos, convocatorias, rúbricas, proyectos, preselección y asignaciones'
 WHERE `id` = 2 AND `nombre` = 'organizador';

UPDATE `roles`
   SET `nombre` = 'docente',
       `descripcion` = 'Docente o evaluador externo: evalúa los proyectos que tiene asignados'
 WHERE `id` = 3 AND `nombre` = 'evaluador';

UPDATE `roles`
   SET `descripcion` = 'Consulta proyectos, resultados y su perfil'
 WHERE `id` = 4 AND `nombre` = 'estudiante';

-- ---------------------------------------------------------------------
-- D2. Registro de proyectos: coordinador (Manual 8.4), no estudiante
-- ---------------------------------------------------------------------
UPDATE `permisos`
   SET `descripcion` = 'Registrar y editar proyectos, integrantes, ODS y evidencias'
 WHERE `id` = 6 AND `nombre` = 'proyectos.registrar';

INSERT IGNORE INTO `rol_permisos` (`rol_id`, `permiso_id`) VALUES (2, 6);
DELETE FROM `rol_permisos` WHERE `rol_id` = 4 AND `permiso_id` = 6;

-- ---------------------------------------------------------------------
-- D4. RN-06: la suma de ponderaciones debe ser exactamente 100
-- ---------------------------------------------------------------------
ALTER TABLE `rubricas` DROP CHECK `chk_rubricas_total`;
ALTER TABLE `rubricas` ADD CONSTRAINT `chk_rubricas_total` CHECK (`total_ponderacion` = 100.00);

-- ---------------------------------------------------------------------
-- D5. RN-10: permisos específicos (grants) por usuario, además de los del rol
-- ---------------------------------------------------------------------
CREATE TABLE `usuario_permisos` (
  `usuario_id`   BIGINT   NOT NULL,
  `permiso_id`   INT      NOT NULL,
  `otorgado_por` BIGINT   NULL,
  `otorgado_en`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`usuario_id`, `permiso_id`),
  KEY `idx_usuario_permisos_permiso` (`permiso_id`),
  KEY `idx_usuario_permisos_otorgado_por` (`otorgado_por`),
  CONSTRAINT `fk_usuario_permisos_usuarios` FOREIGN KEY (`usuario_id`)   REFERENCES `usuarios` (`id`) ON DELETE CASCADE  ON UPDATE CASCADE,
  CONSTRAINT `fk_usuario_permisos_permisos` FOREIGN KEY (`permiso_id`)   REFERENCES `permisos` (`id`) ON DELETE CASCADE  ON UPDATE CASCADE,
  CONSTRAINT `fk_usuario_permisos_otorgante` FOREIGN KEY (`otorgado_por`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------------------
-- D6. Foto de perfil (Manual 11.3)
-- ---------------------------------------------------------------------
ALTER TABLE `usuarios`
  ADD COLUMN `foto_url` VARCHAR(500) NULL AFTER `apellido`;

-- ---------------------------------------------------------------------
-- Auditoría: bitacora como outbox hacia MongoDB (colección audit_events)
--   evento_uuid  identificador del evento; es el _id lógico en MongoDB (idempotencia)
--   categoria    autenticacion | usuario | catalogo | evento | proyecto | rubrica | evaluacion | resultado
--   contexto     JSON con actor (email, rol), petición (ip, user_agent, request_id, ruta)
--                y referencias de filtro (evento_id, proyecto_id)
--   publicado_en NULL = pendiente de copiar a MongoDB
-- ---------------------------------------------------------------------
ALTER TABLE `bitacora`
  ADD COLUMN `evento_uuid`  CHAR(36)     NULL AFTER `id`,
  ADD COLUMN `categoria`    VARCHAR(30)  NOT NULL DEFAULT 'general' AFTER `usuario_id`,
  MODIFY COLUMN `accion`    VARCHAR(40)  NOT NULL,
  MODIFY COLUMN `entidad_id` BIGINT      NULL COMMENT 'NULL cuando no aplica (p. ej. login fallido con correo inexistente)',
  ADD COLUMN `contexto`     JSON         NULL AFTER `valores_nuevos`,
  ADD COLUMN `publicado_en` DATETIME     NULL,
  ADD COLUMN `intentos`     INT          NOT NULL DEFAULT 0,
  ADD COLUMN `ultimo_error` VARCHAR(500) NULL;

-- Las filas existentes (la de demostración) reciben un UUID.
-- "id > 0" permite ejecutar esto con Safe Updates activado en Workbench.
UPDATE `bitacora` SET `evento_uuid` = UUID() WHERE `id` > 0 AND `evento_uuid` IS NULL;

ALTER TABLE `bitacora`
  MODIFY COLUMN `evento_uuid` CHAR(36) NOT NULL,
  ADD UNIQUE KEY `uq_bitacora_evento_uuid` (`evento_uuid`),
  ADD KEY `idx_bitacora_pendientes` (`publicado_en`, `id`),
  ADD KEY `idx_bitacora_categoria` (`categoria`, `creado_en`);

-- ---------------------------------------------------------------------
-- D3. RN-02: la evaluación de fase final exige proyecto preseleccionado
--     (redefine el trigger de v3 conservando todas sus reglas)
-- ---------------------------------------------------------------------
DROP TRIGGER IF EXISTS `trg_evaluaciones_bi`;

DELIMITER $$

CREATE TRIGGER `trg_evaluaciones_bi` BEFORE INSERT ON `evaluaciones`
FOR EACH ROW
BEGIN
  DECLARE v_estado_rubrica VARCHAR(20);
  DECLARE v_fase           VARCHAR(20);
  DECLARE v_estatus        VARCHAR(20);
  DECLARE v_eliminado      DATETIME;

  SELECT estado, fase INTO v_estado_rubrica, v_fase FROM rubricas WHERE id = NEW.rubrica_id;
  SELECT estatus, eliminado_en INTO v_estatus, v_eliminado FROM proyectos WHERE id = NEW.proyecto_id;

  IF v_estado_rubrica = 'borrador' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La rubrica debe estar publicada antes de evaluar';
  END IF;
  IF v_eliminado IS NOT NULL THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'El proyecto fue eliminado y no puede evaluarse';
  END IF;
  IF v_fase = 'final' AND v_estatus NOT IN ('preseleccionado', 'evaluado') THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'El proyecto debe estar preseleccionado para la evaluacion final (RN-02)';
  END IF;
  IF NOT EXISTS (
      SELECT 1 FROM evaluador_asignaciones a
      WHERE a.evento_id = NEW.evento_id
        AND a.evaluador_id = NEW.evaluador_id
        AND (a.proyecto_id IS NULL OR a.proyecto_id = NEW.proyecto_id)) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'El evaluador no esta asignado a este proyecto o evento';
  END IF;
  IF NEW.estado = 'completada' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Una evaluacion se crea en_proceso y se completa despues de capturar sus criterios';
  END IF;
  SET NEW.puntaje_obtenido = 0;
END$$

DELIMITER ;

-- =====================================================================
-- Verificación (resultados esperados en los comentarios)
-- =====================================================================

-- Debe mostrar 0003_v3 y 0004_v4
SELECT version, aplicada_en FROM schema_migraciones ORDER BY version;

-- Debe mostrar: 1 administrador, 2 coordinador, 3 docente, 4 estudiante
SELECT id, nombre FROM roles ORDER BY id;

-- proyectos.registrar: debe aparecer en administrador y coordinador, NO en estudiante
SELECT r.nombre AS rol FROM rol_permisos rp JOIN roles r ON r.id = rp.rol_id
WHERE rp.permiso_id = 6 ORDER BY r.id;

-- Debe dar 20, igual que antes: se agregó uno al coordinador y se quitó uno al estudiante
-- (v3 tiene 11 del administrador + 7 del coordinador + 1 del docente + 1 del estudiante)
SELECT COUNT(*) AS rol_permisos FROM rol_permisos;

-- Debe dar 28 tablas (26 + usuario_permisos + schema_migraciones)
SELECT COUNT(*) AS tablas FROM information_schema.tables
WHERE table_schema = 'pei_db' AND table_type = 'BASE TABLE';

-- Debe dar 19 triggers (se redefinió uno, no se agregó)
SELECT COUNT(*) AS triggers FROM information_schema.triggers WHERE trigger_schema = 'pei_db';

-- La fila de demostración de bitacora debe tener UUID y publicado_en NULL (pendiente)
SELECT id, evento_uuid, categoria, accion, publicado_en FROM bitacora;


-- Registrar la migración después de aplicar todos los cambios
INSERT INTO `schema_migraciones` (`version`, `descripcion`)
VALUES ('0004_v4', 'Roles según RN-09, preselección RN-02, ponderación 100, grants por usuario, foto, outbox');