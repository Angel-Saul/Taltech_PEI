-- =====================================================================
-- pei_db · Esquema base v3 (0003_v3)
--
-- Estructura y datos iniciales con los que se construyó la base actual,
-- antes de la migración 0004_v4. Se obtuvo de la base v3 restaurada
-- (MySQL 9.5.0, 2026-11-23), con estos ajustes para poder ejecutarlo en
-- cualquier servidor sin riesgo:
--   * Sin DROP TABLE / DROP EVENT: si pei_db ya tiene tablas, el script se
--     detiene en el primer CREATE TABLE y no borra nada.
--   * Sin DEFINER: triggers y evento quedan a nombre de quien ejecuta.
--   * Sin GTID_PURGED ni SQL_LOG_BIN (requieren privilegios de servidor).
--
-- Contenido: 26 tablas, 19 triggers, el evento ev_limpiar_tokens y datos
-- de DEMOSTRACIÓN (roles, permisos, ODS, carreras, usuarios @pei.demo,
-- un evento y dos proyectos). Las cuentas demo usan la contraseña
-- Demo2026! (documentada en el README): cámbiala fuera de desarrollo.
--
-- Orden de instalación (servidor SIN la base pei_db; desde sei-api/):
--   1. mysql -u root -p -P 40343 < db/mysql/0003_v3_base.sql
--   2. mysql -u root -p -P 40343 < db/mysql/0004_v4.sql
--   3. mongosh "mongodb://localhost:27017" db/mongo/init.js
--   4. (opcional) mysql -u root -p -P 40343 < db/mysql/usuario_app_opcional.sql
-- No lo ejecutes sobre una base pei_db que ya existe.
-- =====================================================================

CREATE DATABASE IF NOT EXISTS `pei_db` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `pei_db`;

/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET @OLD_CHARACTER_SET_RESULTS=@@CHARACTER_SET_RESULTS */;
/*!40101 SET @OLD_COLLATION_CONNECTION=@@COLLATION_CONNECTION */;
/*!50503 SET NAMES utf8mb4 */;
/*!40103 SET @OLD_TIME_ZONE=@@TIME_ZONE */;
/*!40103 SET TIME_ZONE='+00:00' */;
/*!40014 SET @OLD_UNIQUE_CHECKS=@@UNIQUE_CHECKS, UNIQUE_CHECKS=0 */;
/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;
/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE, SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;
/*!40111 SET @OLD_SQL_NOTES=@@SQL_NOTES, SQL_NOTES=0 */;

--
--


--
-- Table structure for table `bitacora`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `bitacora` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `usuario_id` bigint DEFAULT NULL,
  `entidad` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Nombre de la tabla afectada',
  `entidad_id` bigint NOT NULL,
  `accion` enum('crear','actualizar','eliminar','cambiar_estado') COLLATE utf8mb4_unicode_ci NOT NULL,
  `valores_anteriores` json DEFAULT NULL,
  `valores_nuevos` json DEFAULT NULL,
  `ip` varchar(45) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_bitacora_entidad` (`entidad`,`entidad_id`),
  KEY `idx_bitacora_usuario` (`usuario_id`,`creado_en`),
  CONSTRAINT `fk_bitacora_usuarios` FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `bitacora`
--

LOCK TABLES `bitacora` WRITE;
/*!40000 ALTER TABLE `bitacora` DISABLE KEYS */;
INSERT INTO `bitacora` VALUES (1,2,'proyectos',1,'cambiar_estado','{\"estatus\": \"registrado\"}','{\"estatus\": \"evaluado\"}',NULL,'2026-11-23 16:19:51');
/*!40000 ALTER TABLE `bitacora` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `carreras`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `carreras` (
  `id` int NOT NULL AUTO_INCREMENT,
  `nombre` varchar(150) COLLATE utf8mb4_unicode_ci NOT NULL,
  `siglas` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `activa` tinyint(1) NOT NULL DEFAULT '1',
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_carreras_nombre` (`nombre`),
  UNIQUE KEY `uq_carreras_siglas` (`siglas`)
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `carreras`
--

LOCK TABLES `carreras` WRITE;
/*!40000 ALTER TABLE `carreras` DISABLE KEYS */;
INSERT INTO `carreras` VALUES (1,'Ingeniería en Tecnologías de la Información','ITI',1,'2026-11-23 16:19:51','2026-11-23 16:19:51');
/*!40000 ALTER TABLE `carreras` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `convocatorias`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `convocatorias` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `evento_id` bigint NOT NULL,
  `titulo` varchar(150) COLLATE utf8mb4_unicode_ci NOT NULL,
  `descripcion` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `url_bases` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Documento de bases (PDF)',
  `estado` enum('borrador','publicada','despublicada') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'borrador',
  `fecha_publicacion` datetime DEFAULT NULL,
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_convocatorias_evento` (`evento_id`),
  CONSTRAINT `fk_convocatorias_eventos` FOREIGN KEY (`evento_id`) REFERENCES `eventos` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `convocatorias`
--

LOCK TABLES `convocatorias` WRITE;
/*!40000 ALTER TABLE `convocatorias` DISABLE KEYS */;
INSERT INTO `convocatorias` VALUES (1,1,'Convocatoria Expo PEI 2026','Se invita a los equipos de ITI a registrar sus proyectos integradores.',NULL,'publicada','2026-11-23 16:19:51','2026-11-23 16:19:51','2026-11-23 16:19:51');
/*!40000 ALTER TABLE `convocatorias` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `criterios_evaluacion`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `criterios_evaluacion` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `rubrica_id` bigint NOT NULL,
  `nombre` varchar(150) COLLATE utf8mb4_unicode_ci NOT NULL,
  `descripcion` text COLLATE utf8mb4_unicode_ci,
  `ponderacion` decimal(5,2) NOT NULL,
  `orden` int NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_criterios_id_rubrica` (`id`,`rubrica_id`),
  UNIQUE KEY `uq_criterios_orden` (`rubrica_id`,`orden`),
  CONSTRAINT `fk_criterios_evaluacion_rubricas` FOREIGN KEY (`rubrica_id`) REFERENCES `rubricas` (`id`) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT `chk_criterios_orden` CHECK ((`orden` >= 1)),
  CONSTRAINT `chk_criterios_ponderacion` CHECK (((`ponderacion` > 0) and (`ponderacion` <= 100)))
) ENGINE=InnoDB AUTO_INCREMENT=5 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `criterios_evaluacion`
--

LOCK TABLES `criterios_evaluacion` WRITE;
/*!40000 ALTER TABLE `criterios_evaluacion` DISABLE KEYS */;
INSERT INTO `criterios_evaluacion` VALUES (1,1,'Innovación','Originalidad de la solución propuesta.',30.00,1),(2,1,'Impacto en los ODS','Contribución medible a los ODS seleccionados.',25.00,2),(3,1,'Viabilidad técnica','Funcionamiento y factibilidad de implementación.',25.00,3),(4,1,'Presentación','Claridad de la exposición y del material.',20.00,4);
/*!40000 ALTER TABLE `criterios_evaluacion` ENABLE KEYS */;
UNLOCK TABLES;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_criterios_bi` BEFORE INSERT ON `criterios_evaluacion` FOR EACH ROW BEGIN
  IF (SELECT estado FROM rubricas WHERE id = NEW.rubrica_id) <> 'borrador' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La rubrica no esta en borrador: no se pueden agregar criterios';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_criterios_bu` BEFORE UPDATE ON `criterios_evaluacion` FOR EACH ROW BEGIN
  IF (SELECT estado FROM rubricas WHERE id = OLD.rubrica_id) <> 'borrador'
     OR (SELECT estado FROM rubricas WHERE id = NEW.rubrica_id) <> 'borrador' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La rubrica no esta en borrador: no se pueden modificar criterios';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_criterios_bd` BEFORE DELETE ON `criterios_evaluacion` FOR EACH ROW BEGIN
  IF (SELECT estado FROM rubricas WHERE id = OLD.rubrica_id) <> 'borrador' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La rubrica no esta en borrador: no se pueden eliminar criterios';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;

--
-- Table structure for table `estudiantes`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `estudiantes` (
  `usuario_id` bigint NOT NULL,
  `matricula` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `grupo_id` int NOT NULL,
  PRIMARY KEY (`usuario_id`),
  UNIQUE KEY `uq_estudiantes_matricula` (`matricula`),
  KEY `idx_estudiantes_grupo` (`grupo_id`),
  CONSTRAINT `fk_estudiantes_grupos` FOREIGN KEY (`grupo_id`) REFERENCES `grupos` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
  CONSTRAINT `fk_estudiantes_usuarios` FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `estudiantes`
--

LOCK TABLES `estudiantes` WRITE;
/*!40000 ALTER TABLE `estudiantes` DISABLE KEYS */;
INSERT INTO `estudiantes` VALUES (5,'ITI2026001',1),(6,'ITI2026002',1),(7,'ITI2026003',1);
/*!40000 ALTER TABLE `estudiantes` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `evaluacion_detalles`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `evaluacion_detalles` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `evaluacion_id` bigint NOT NULL,
  `rubrica_id` bigint NOT NULL,
  `criterio_id` bigint NOT NULL,
  `nivel_desempeno_id` bigint NOT NULL,
  `puntaje_criterio` decimal(5,2) NOT NULL DEFAULT '0.00' COMMENT 'ponderacion × porcentaje_nivel / 100 (lo calcula un trigger)',
  `observacion` text COLLATE utf8mb4_unicode_ci,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_detalles_evaluacion_criterio` (`evaluacion_id`,`criterio_id`),
  KEY `idx_detalles_evaluacion_rubrica` (`evaluacion_id`,`rubrica_id`),
  KEY `idx_detalles_criterio_rubrica` (`criterio_id`,`rubrica_id`),
  KEY `idx_detalles_nivel_criterio` (`nivel_desempeno_id`,`criterio_id`),
  CONSTRAINT `fk_detalles_criterio` FOREIGN KEY (`criterio_id`, `rubrica_id`) REFERENCES `criterios_evaluacion` (`id`, `rubrica_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_detalles_evaluacion` FOREIGN KEY (`evaluacion_id`, `rubrica_id`) REFERENCES `evaluaciones` (`id`, `rubrica_id`) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT `fk_detalles_nivel` FOREIGN KEY (`nivel_desempeno_id`, `criterio_id`) REFERENCES `niveles_desempeno` (`id`, `criterio_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_detalles_puntaje` CHECK ((`puntaje_criterio` between 0 and 100))
) ENGINE=InnoDB AUTO_INCREMENT=22 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `evaluacion_detalles`
--

LOCK TABLES `evaluacion_detalles` WRITE;
/*!40000 ALTER TABLE `evaluacion_detalles` DISABLE KEYS */;
INSERT INTO `evaluacion_detalles` VALUES (1,1,1,1,4,30.00,NULL),(2,1,1,2,7,18.75,NULL),(3,1,1,3,2,25.00,NULL),(4,1,1,4,5,15.00,NULL),(8,2,1,1,8,22.50,NULL),(9,2,1,2,3,25.00,NULL),(10,2,1,3,6,18.75,NULL),(11,2,1,4,1,20.00,NULL),(15,3,1,1,12,15.00,NULL),(16,3,1,2,7,18.75,NULL),(17,3,1,3,10,12.50,NULL),(18,3,1,4,5,15.00,NULL);
/*!40000 ALTER TABLE `evaluacion_detalles` ENABLE KEYS */;
UNLOCK TABLES;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_detalles_bi` BEFORE INSERT ON `evaluacion_detalles` FOR EACH ROW BEGIN
  DECLARE v_puntaje DECIMAL(5,2);
  IF (SELECT estado FROM evaluaciones WHERE id = NEW.evaluacion_id) = 'completada' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La evaluacion ya esta completada';
  END IF;
  SET NEW.rubrica_id = (SELECT rubrica_id FROM evaluaciones WHERE id = NEW.evaluacion_id);
  SELECT ROUND(c.ponderacion * n.porcentaje_nivel / 100, 2) INTO v_puntaje
    FROM criterios_evaluacion c JOIN niveles_desempeno n ON n.criterio_id = c.id
   WHERE c.id = NEW.criterio_id AND n.id = NEW.nivel_desempeno_id AND c.rubrica_id = NEW.rubrica_id;
  IF v_puntaje IS NULL THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'El nivel no corresponde al criterio, o el criterio no pertenece a la rubrica de la evaluacion';
  END IF;
  SET NEW.puntaje_criterio = v_puntaje;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_detalles_ai` AFTER INSERT ON `evaluacion_detalles` FOR EACH ROW BEGIN
  UPDATE evaluaciones
     SET puntaje_obtenido = (SELECT IFNULL(SUM(puntaje_criterio), 0) FROM evaluacion_detalles WHERE evaluacion_id = NEW.evaluacion_id)
   WHERE id = NEW.evaluacion_id;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_detalles_bu` BEFORE UPDATE ON `evaluacion_detalles` FOR EACH ROW BEGIN
  DECLARE v_puntaje DECIMAL(5,2);
  IF (SELECT estado FROM evaluaciones WHERE id = OLD.evaluacion_id) = 'completada' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La evaluacion ya esta completada';
  END IF;
  IF NEW.evaluacion_id <> OLD.evaluacion_id OR NEW.criterio_id <> OLD.criterio_id OR NEW.rubrica_id <> OLD.rubrica_id THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Solo se puede cambiar el nivel y la observacion de un criterio calificado';
  END IF;
  SELECT ROUND(c.ponderacion * n.porcentaje_nivel / 100, 2) INTO v_puntaje
    FROM criterios_evaluacion c JOIN niveles_desempeno n ON n.criterio_id = c.id
   WHERE c.id = NEW.criterio_id AND n.id = NEW.nivel_desempeno_id;
  IF v_puntaje IS NULL THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'El nivel no corresponde al criterio';
  END IF;
  SET NEW.puntaje_criterio = v_puntaje;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_detalles_au` AFTER UPDATE ON `evaluacion_detalles` FOR EACH ROW BEGIN
  UPDATE evaluaciones
     SET puntaje_obtenido = (SELECT IFNULL(SUM(puntaje_criterio), 0) FROM evaluacion_detalles WHERE evaluacion_id = NEW.evaluacion_id)
   WHERE id = NEW.evaluacion_id;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_detalles_bd` BEFORE DELETE ON `evaluacion_detalles` FOR EACH ROW BEGIN
  IF (SELECT estado FROM evaluaciones WHERE id = OLD.evaluacion_id) = 'completada' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La evaluacion ya esta completada';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_detalles_ad` AFTER DELETE ON `evaluacion_detalles` FOR EACH ROW BEGIN
  UPDATE evaluaciones
     SET puntaje_obtenido = (SELECT IFNULL(SUM(puntaje_criterio), 0) FROM evaluacion_detalles WHERE evaluacion_id = OLD.evaluacion_id)
   WHERE id = OLD.evaluacion_id;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;

--
-- Table structure for table `evaluaciones`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `evaluaciones` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `proyecto_id` bigint NOT NULL,
  `evento_id` bigint NOT NULL,
  `evaluador_id` bigint NOT NULL,
  `rubrica_id` bigint NOT NULL,
  `puntaje_obtenido` decimal(5,2) NOT NULL DEFAULT '0.00' COMMENT 'Suma de evaluacion_detalles (lo mantiene un trigger)',
  `observaciones` text COLLATE utf8mb4_unicode_ci,
  `estado` enum('en_proceso','completada') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'en_proceso',
  `fecha_evaluacion` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `fecha_completada` datetime DEFAULT NULL,
  `actualizado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_evaluaciones_proyecto_evaluador` (`proyecto_id`,`evaluador_id`,`rubrica_id`),
  UNIQUE KEY `uq_evaluaciones_id_rubrica` (`id`,`rubrica_id`),
  KEY `idx_evaluaciones_proyecto_evento` (`proyecto_id`,`evento_id`),
  KEY `idx_evaluaciones_rubrica_evento` (`rubrica_id`,`evento_id`),
  KEY `idx_evaluaciones_evaluador_estado` (`evaluador_id`,`estado`),
  CONSTRAINT `fk_evaluaciones_proyecto_evento` FOREIGN KEY (`proyecto_id`, `evento_id`) REFERENCES `proyectos` (`id`, `evento_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_evaluaciones_rubrica_evento` FOREIGN KEY (`rubrica_id`, `evento_id`) REFERENCES `rubricas` (`id`, `evento_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_evaluaciones_usuarios` FOREIGN KEY (`evaluador_id`) REFERENCES `usuarios` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_evaluaciones_puntaje` CHECK ((`puntaje_obtenido` between 0 and 100))
) ENGINE=InnoDB AUTO_INCREMENT=4 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `evaluaciones`
--

LOCK TABLES `evaluaciones` WRITE;
/*!40000 ALTER TABLE `evaluaciones` DISABLE KEYS */;
INSERT INTO `evaluaciones` VALUES (1,1,1,3,1,88.75,'Prototipo funcional y bien justificado.','completada','2026-11-23 16:19:51','2026-11-23 16:19:51','2026-11-23 16:19:51'),(2,1,1,4,1,86.25,'Alto impacto social; falta plan de escalamiento.','completada','2026-11-23 16:19:51','2026-11-23 16:19:51','2026-11-23 16:19:51'),(3,2,1,3,1,61.25,'Buena idea; el prototipo aún es parcial.','completada','2026-11-23 16:19:51','2026-11-23 16:19:51','2026-11-23 16:19:51');
/*!40000 ALTER TABLE `evaluaciones` ENABLE KEYS */;
UNLOCK TABLES;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_evaluaciones_bi` BEFORE INSERT ON `evaluaciones` FOR EACH ROW BEGIN
  IF (SELECT estado FROM rubricas WHERE id = NEW.rubrica_id) = 'borrador' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La rubrica debe estar publicada antes de evaluar';
  END IF;
  IF NOT EXISTS (
      SELECT 1 FROM evaluador_asignaciones a
      WHERE a.evento_id = NEW.evento_id
        AND a.evaluador_id = NEW.evaluador_id
        AND (a.proyecto_id IS NULL OR a.proyecto_id = NEW.proyecto_id)) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'El evaluador no esta asignado a este proyecto o evento';
  END IF;
  SET NEW.puntaje_obtenido = 0;
  IF NEW.estado = 'completada' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Una evaluacion se crea en_proceso y se completa despues de capturar sus criterios';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_evaluaciones_ai` AFTER INSERT ON `evaluaciones` FOR EACH ROW BEGIN
  UPDATE rubricas SET estado = 'bloqueada' WHERE id = NEW.rubrica_id AND estado = 'publicada';
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_evaluaciones_bu` BEFORE UPDATE ON `evaluaciones` FOR EACH ROW BEGIN
  DECLARE v_capturados INT;
  DECLARE v_criterios  INT;
  IF NEW.proyecto_id <> OLD.proyecto_id OR NEW.evaluador_id <> OLD.evaluador_id
     OR NEW.rubrica_id <> OLD.rubrica_id OR NEW.evento_id <> OLD.evento_id THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'No se puede cambiar el proyecto, evaluador, evento o rubrica de una evaluacion';
  END IF;
  IF NEW.estado = 'completada' AND OLD.estado = 'en_proceso' THEN
    SELECT COUNT(*) INTO v_capturados FROM evaluacion_detalles WHERE evaluacion_id = NEW.id;
    SELECT COUNT(*) INTO v_criterios  FROM criterios_evaluacion WHERE rubrica_id = NEW.rubrica_id;
    IF v_capturados < v_criterios THEN
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Faltan criterios por calificar para completar la evaluacion';
    END IF;
    SET NEW.fecha_completada = NOW();
  END IF;
  IF NEW.estado = 'en_proceso' AND OLD.estado = 'completada' THEN
    SET NEW.fecha_completada = NULL;
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;

--
-- Table structure for table `evaluador_asignaciones`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `evaluador_asignaciones` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `evento_id` bigint NOT NULL,
  `evaluador_id` bigint NOT NULL,
  `proyecto_id` bigint DEFAULT NULL,
  `proyecto_clave` bigint GENERATED ALWAYS AS (ifnull(`proyecto_id`,0)) STORED,
  `asignado_por` bigint DEFAULT NULL,
  `asignado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_asignacion` (`evento_id`,`evaluador_id`,`proyecto_clave`),
  KEY `idx_asignaciones_evaluador` (`evaluador_id`),
  KEY `idx_asignaciones_proyecto` (`proyecto_id`,`evento_id`),
  KEY `idx_asignaciones_asignado_por` (`asignado_por`),
  CONSTRAINT `fk_asig_asignador` FOREIGN KEY (`asignado_por`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL ON UPDATE CASCADE,
  CONSTRAINT `fk_asig_evaluador` FOREIGN KEY (`evaluador_id`) REFERENCES `usuarios` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_asig_evento` FOREIGN KEY (`evento_id`) REFERENCES `eventos` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_asig_proyecto` FOREIGN KEY (`proyecto_id`, `evento_id`) REFERENCES `proyectos` (`id`, `evento_id`) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `evaluador_asignaciones`
--

LOCK TABLES `evaluador_asignaciones` WRITE;
/*!40000 ALTER TABLE `evaluador_asignaciones` DISABLE KEYS */;
INSERT INTO `evaluador_asignaciones` (`id`, `evento_id`, `evaluador_id`, `proyecto_id`, `asignado_por`, `asignado_en`) VALUES (1,1,3,NULL,2,'2026-11-23 16:19:51'),(2,1,4,1,2,'2026-11-23 16:19:51');
/*!40000 ALTER TABLE `evaluador_asignaciones` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `evaluadores`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `evaluadores` (
  `usuario_id` bigint NOT NULL,
  `tipo` enum('interno','externo') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'interno',
  `institucion` varchar(150) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `especialidad` varchar(150) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  PRIMARY KEY (`usuario_id`),
  CONSTRAINT `fk_evaluadores_usuarios` FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `evaluadores`
--

LOCK TABLES `evaluadores` WRITE;
/*!40000 ALTER TABLE `evaluadores` DISABLE KEYS */;
INSERT INTO `evaluadores` VALUES (3,'interno',NULL,'Desarrollo de software'),(4,'externo','Cámara de la Industria','Innovación y emprendimiento');
/*!40000 ALTER TABLE `evaluadores` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `eventos`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `eventos` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `nombre` varchar(150) COLLATE utf8mb4_unicode_ci NOT NULL,
  `descripcion` text COLLATE utf8mb4_unicode_ci,
  `fecha_inicio` date NOT NULL,
  `fecha_cierre` date NOT NULL,
  `inicio_registro` date NOT NULL,
  `limite_registro` date NOT NULL,
  `estado` enum('borrador','en_curso','concluido','cancelado') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'borrador',
  `organizador` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Nombre mostrado (área o departamento)',
  `carrera_id` int NOT NULL,
  `creado_por` bigint DEFAULT NULL,
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `eliminado_en` datetime DEFAULT NULL COMMENT 'Borrado lógico',
  PRIMARY KEY (`id`),
  KEY `idx_eventos_carrera` (`carrera_id`),
  KEY `idx_eventos_estado` (`estado`,`fecha_inicio`),
  KEY `idx_eventos_creado_por` (`creado_por`),
  CONSTRAINT `fk_eventos_carreras` FOREIGN KEY (`carrera_id`) REFERENCES `carreras` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
  CONSTRAINT `fk_eventos_creado_por` FOREIGN KEY (`creado_por`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL ON UPDATE CASCADE,
  CONSTRAINT `chk_eventos_fechas` CHECK (((`fecha_cierre` >= `fecha_inicio`) and (`limite_registro` >= `inicio_registro`) and (`limite_registro` <= `fecha_cierre`)))
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `eventos`
--

LOCK TABLES `eventos` WRITE;
/*!40000 ALTER TABLE `eventos` DISABLE KEYS */;
INSERT INTO `eventos` VALUES (1,'Expo PEI 2026','Exposición de proyectos integradores alineados a los ODS.','2026-12-01','2026-12-05','2026-11-10','2026-11-30','en_curso','Dirección de ITI',1,2,'2026-11-23 16:19:51','2026-11-23 16:19:51',NULL);
/*!40000 ALTER TABLE `eventos` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `grupos`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `grupos` (
  `id` int NOT NULL AUTO_INCREMENT,
  `nombre` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `cuatrimestre` int NOT NULL,
  `periodo` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Ciclo escolar, p. ej. 2026-3 (sep-dic 2026)',
  `carrera_id` int NOT NULL,
  `activo` tinyint(1) NOT NULL DEFAULT '1',
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_grupos_id_carrera` (`id`,`carrera_id`),
  UNIQUE KEY `uq_grupos_nombre_periodo` (`carrera_id`,`nombre`,`periodo`),
  CONSTRAINT `fk_grupos_carreras` FOREIGN KEY (`carrera_id`) REFERENCES `carreras` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
  CONSTRAINT `chk_grupos_cuatrimestre` CHECK ((`cuatrimestre` between 1 and 12))
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `grupos`
--

LOCK TABLES `grupos` WRITE;
/*!40000 ALTER TABLE `grupos` DISABLE KEYS */;
INSERT INTO `grupos` VALUES (1,'ITI-7A',7,'2026-3',1,1,'2026-11-23 16:19:51','2026-11-23 16:19:51');
/*!40000 ALTER TABLE `grupos` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `niveles_desempeno`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `niveles_desempeno` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `criterio_id` bigint NOT NULL,
  `nivel` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `descripcion` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `porcentaje_nivel` decimal(5,2) NOT NULL COMMENT '% de la ponderación del criterio que otorga este nivel',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_niveles_id_criterio` (`id`,`criterio_id`),
  UNIQUE KEY `uq_niveles_criterio_nivel` (`criterio_id`,`nivel`),
  CONSTRAINT `fk_niveles_desempeno_criterios` FOREIGN KEY (`criterio_id`) REFERENCES `criterios_evaluacion` (`id`) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT `chk_niveles_porcentaje` CHECK ((`porcentaje_nivel` between 0 and 100))
) ENGINE=InnoDB AUTO_INCREMENT=32 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `niveles_desempeno`
--

LOCK TABLES `niveles_desempeno` WRITE;
/*!40000 ALTER TABLE `niveles_desempeno` DISABLE KEYS */;
INSERT INTO `niveles_desempeno` VALUES (1,4,'Excelente','Cumple el criterio de forma sobresaliente.',100.00),(2,3,'Excelente','Cumple el criterio de forma sobresaliente.',100.00),(3,2,'Excelente','Cumple el criterio de forma sobresaliente.',100.00),(4,1,'Excelente','Cumple el criterio de forma sobresaliente.',100.00),(5,4,'Bueno','Cumple el criterio con detalles menores.',75.00),(6,3,'Bueno','Cumple el criterio con detalles menores.',75.00),(7,2,'Bueno','Cumple el criterio con detalles menores.',75.00),(8,1,'Bueno','Cumple el criterio con detalles menores.',75.00),(9,4,'Suficiente','Cumple el criterio de forma básica.',50.00),(10,3,'Suficiente','Cumple el criterio de forma básica.',50.00),(11,2,'Suficiente','Cumple el criterio de forma básica.',50.00),(12,1,'Suficiente','Cumple el criterio de forma básica.',50.00),(13,4,'Insuficiente','No cumple el criterio.',25.00),(14,3,'Insuficiente','No cumple el criterio.',25.00),(15,2,'Insuficiente','No cumple el criterio.',25.00),(16,1,'Insuficiente','No cumple el criterio.',25.00);
/*!40000 ALTER TABLE `niveles_desempeno` ENABLE KEYS */;
UNLOCK TABLES;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_niveles_bi` BEFORE INSERT ON `niveles_desempeno` FOR EACH ROW BEGIN
  IF (SELECT r.estado FROM criterios_evaluacion c JOIN rubricas r ON r.id = c.rubrica_id
      WHERE c.id = NEW.criterio_id) <> 'borrador' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La rubrica no esta en borrador: no se pueden agregar niveles';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_niveles_bu` BEFORE UPDATE ON `niveles_desempeno` FOR EACH ROW BEGIN
  IF (SELECT r.estado FROM criterios_evaluacion c JOIN rubricas r ON r.id = c.rubrica_id
      WHERE c.id = OLD.criterio_id) <> 'borrador'
     OR (SELECT r.estado FROM criterios_evaluacion c JOIN rubricas r ON r.id = c.rubrica_id
      WHERE c.id = NEW.criterio_id) <> 'borrador' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La rubrica no esta en borrador: no se pueden modificar niveles';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_niveles_bd` BEFORE DELETE ON `niveles_desempeno` FOR EACH ROW BEGIN
  IF (SELECT r.estado FROM criterios_evaluacion c JOIN rubricas r ON r.id = c.rubrica_id
      WHERE c.id = OLD.criterio_id) <> 'borrador' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La rubrica no esta en borrador: no se pueden eliminar niveles';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;

--
-- Table structure for table `ods`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ods` (
  `id` int NOT NULL AUTO_INCREMENT,
  `numero` int NOT NULL,
  `nombre` varchar(150) COLLATE utf8mb4_unicode_ci NOT NULL,
  `descripcion` text COLLATE utf8mb4_unicode_ci,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_ods_numero` (`numero`),
  CONSTRAINT `chk_ods_numero` CHECK ((`numero` between 1 and 17))
) ENGINE=InnoDB AUTO_INCREMENT=18 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `ods`
--

LOCK TABLES `ods` WRITE;
/*!40000 ALTER TABLE `ods` DISABLE KEYS */;
INSERT INTO `ods` VALUES (1,1,'Fin de la pobreza',NULL),(2,2,'Hambre cero',NULL),(3,3,'Salud y bienestar',NULL),(4,4,'Educación de calidad',NULL),(5,5,'Igualdad de género',NULL),(6,6,'Agua limpia y saneamiento',NULL),(7,7,'Energía asequible y no contaminante',NULL),(8,8,'Trabajo decente y crecimiento económico',NULL),(9,9,'Industria, innovación e infraestructura',NULL),(10,10,'Reducción de las desigualdades',NULL),(11,11,'Ciudades y comunidades sostenibles',NULL),(12,12,'Producción y consumo responsables',NULL),(13,13,'Acción por el clima',NULL),(14,14,'Vida submarina',NULL),(15,15,'Vida de ecosistemas terrestres',NULL),(16,16,'Paz, justicia e instituciones sólidas',NULL),(17,17,'Alianzas para lograr los objetivos',NULL);
/*!40000 ALTER TABLE `ods` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `permisos`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `permisos` (
  `id` int NOT NULL AUTO_INCREMENT,
  `nombre` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `bit_mask` bigint NOT NULL,
  `descripcion` text COLLATE utf8mb4_unicode_ci,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_permisos_nombre` (`nombre`),
  UNIQUE KEY `uq_permisos_bit_mask` (`bit_mask`),
  CONSTRAINT `chk_permisos_bit` CHECK (((`bit_mask` > 0) and ((`bit_mask` & (`bit_mask` - 1)) = 0)))
) ENGINE=InnoDB AUTO_INCREMENT=12 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `permisos`
--

LOCK TABLES `permisos` WRITE;
/*!40000 ALTER TABLE `permisos` DISABLE KEYS */;
INSERT INTO `permisos` VALUES (1,'usuarios.gestionar',1,'Crear, editar y desactivar usuarios'),(2,'catalogos.gestionar',2,'Carreras, grupos y ODS'),(3,'eventos.gestionar',4,'Crear y editar eventos y convocatorias'),(4,'rubricas.gestionar',8,'Crear, editar y publicar rúbricas'),(5,'evaluadores.asignar',16,'Asignar evaluadores a eventos y proyectos'),(6,'proyectos.registrar',32,'Registrar y editar el proyecto propio'),(7,'proyectos.ver_todos',64,'Consultar todos los proyectos de un evento'),(8,'proyectos.cambiar_estatus',128,'Preseleccionar o descartar proyectos'),(9,'evaluaciones.capturar',256,'Capturar evaluaciones asignadas'),(10,'resultados.publicar',512,'Publicar ranking y resultados'),(11,'reportes.ver',1024,'Consultar reportes y bitácora');
/*!40000 ALTER TABLE `permisos` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `proyecto_estudiantes`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `proyecto_estudiantes` (
  `proyecto_id` bigint NOT NULL,
  `evento_id` bigint NOT NULL COMMENT 'Copia del evento del proyecto; permite 1 proyecto por estudiante por evento',
  `estudiante_id` bigint NOT NULL,
  `es_lider` tinyint(1) NOT NULL DEFAULT '0',
  `lider_unico` tinyint GENERATED ALWAYS AS (if((`es_lider` = 1),1,NULL)) STORED,
  PRIMARY KEY (`proyecto_id`,`estudiante_id`),
  UNIQUE KEY `uq_estudiante_evento` (`evento_id`,`estudiante_id`),
  UNIQUE KEY `uq_proyecto_lider` (`proyecto_id`,`lider_unico`),
  KEY `idx_proyecto_estudiantes_estudiante` (`estudiante_id`),
  KEY `fk_proyecto_estudiantes_proyecto` (`proyecto_id`,`evento_id`),
  CONSTRAINT `fk_proyecto_estudiantes_estudiantes` FOREIGN KEY (`estudiante_id`) REFERENCES `estudiantes` (`usuario_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_proyecto_estudiantes_proyecto` FOREIGN KEY (`proyecto_id`, `evento_id`) REFERENCES `proyectos` (`id`, `evento_id`) ON DELETE CASCADE ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `proyecto_estudiantes`
--

LOCK TABLES `proyecto_estudiantes` WRITE;
/*!40000 ALTER TABLE `proyecto_estudiantes` DISABLE KEYS */;
INSERT INTO `proyecto_estudiantes` (`proyecto_id`, `evento_id`, `estudiante_id`, `es_lider`) VALUES (1,1,5,1),(1,1,6,0),(2,1,7,1);
/*!40000 ALTER TABLE `proyecto_estudiantes` ENABLE KEYS */;
UNLOCK TABLES;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_proyecto_estudiantes_bi` BEFORE INSERT ON `proyecto_estudiantes` FOR EACH ROW BEGIN
  SET NEW.evento_id = (SELECT evento_id FROM proyectos WHERE id = NEW.proyecto_id);
  IF (SELECT grupo_id FROM estudiantes WHERE usuario_id = NEW.estudiante_id)
     <> (SELECT grupo_id FROM proyectos WHERE id = NEW.proyecto_id) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'El estudiante no pertenece al grupo del proyecto';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_proyecto_estudiantes_bu` BEFORE UPDATE ON `proyecto_estudiantes` FOR EACH ROW BEGIN
  IF NEW.proyecto_id <> OLD.proyecto_id OR NEW.estudiante_id <> OLD.estudiante_id OR NEW.evento_id <> OLD.evento_id THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Para cambiar de proyecto o de estudiante, elimina el registro y crea uno nuevo';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;

--
-- Table structure for table `proyecto_evidencias`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `proyecto_evidencias` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `proyecto_id` bigint NOT NULL,
  `nombre_archivo` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `url_archivo` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tipo_mime` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tamano_bytes` bigint DEFAULT NULL,
  `sha256` char(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `subido_por` bigint DEFAULT NULL,
  `fecha_carga` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_proyecto_evidencias_proyecto` (`proyecto_id`),
  KEY `idx_proyecto_evidencias_subido_por` (`subido_por`),
  CONSTRAINT `fk_proyecto_evidencias_proyectos` FOREIGN KEY (`proyecto_id`) REFERENCES `proyectos` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_proyecto_evidencias_usuarios` FOREIGN KEY (`subido_por`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL ON UPDATE CASCADE,
  CONSTRAINT `chk_evidencias_tamano` CHECK (((`tamano_bytes` is null) or (`tamano_bytes` >= 0)))
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `proyecto_evidencias`
--

LOCK TABLES `proyecto_evidencias` WRITE;
/*!40000 ALTER TABLE `proyecto_evidencias` DISABLE KEYS */;
INSERT INTO `proyecto_evidencias` VALUES (1,1,'prototipo_aguaviva.pdf','/uploads/demo/prototipo_aguaviva.pdf','application/pdf',524288,NULL,5,'2026-11-23 16:19:51');
/*!40000 ALTER TABLE `proyecto_evidencias` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `proyecto_ods`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `proyecto_ods` (
  `proyecto_id` bigint NOT NULL,
  `ods_id` int NOT NULL,
  PRIMARY KEY (`proyecto_id`,`ods_id`),
  KEY `idx_proyecto_ods_ods` (`ods_id`),
  CONSTRAINT `fk_proyecto_ods_ods` FOREIGN KEY (`ods_id`) REFERENCES `ods` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
  CONSTRAINT `fk_proyecto_ods_proyectos` FOREIGN KEY (`proyecto_id`) REFERENCES `proyectos` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `proyecto_ods`
--

LOCK TABLES `proyecto_ods` WRITE;
/*!40000 ALTER TABLE `proyecto_ods` DISABLE KEYS */;
INSERT INTO `proyecto_ods` VALUES (1,3),(1,6),(2,11),(2,12);
/*!40000 ALTER TABLE `proyecto_ods` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `proyectos`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `proyectos` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `nombre` varchar(150) COLLATE utf8mb4_unicode_ci NOT NULL,
  `descripcion` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `carrera_id` int NOT NULL,
  `grupo_id` int NOT NULL,
  `evento_id` bigint NOT NULL,
  `estatus` enum('registrado','preseleccionado','evaluado','descartado') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'registrado',
  `puntaje_final` decimal(5,2) DEFAULT NULL COMMENT 'NULL hasta que se evalúa; lo calcula el backend',
  `fecha_registro` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `eliminado_en` datetime DEFAULT NULL COMMENT 'Borrado lógico',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_proyectos_id_evento` (`id`,`evento_id`),
  KEY `idx_proyectos_grupo_carrera` (`grupo_id`,`carrera_id`),
  KEY `idx_proyectos_carrera` (`carrera_id`),
  KEY `idx_proyectos_evento_estatus` (`evento_id`,`estatus`),
  KEY `idx_proyectos_ranking` (`evento_id`,`puntaje_final`),
  CONSTRAINT `fk_proyectos_carreras` FOREIGN KEY (`carrera_id`) REFERENCES `carreras` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_proyectos_eventos` FOREIGN KEY (`evento_id`) REFERENCES `eventos` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_proyectos_grupo_carrera` FOREIGN KEY (`grupo_id`, `carrera_id`) REFERENCES `grupos` (`id`, `carrera_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_proyectos_puntaje` CHECK (((`puntaje_final` is null) or (`puntaje_final` between 0 and 100)))
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `proyectos`
--

LOCK TABLES `proyectos` WRITE;
/*!40000 ALTER TABLE `proyectos` DISABLE KEYS */;
INSERT INTO `proyectos` VALUES (1,'AguaViva','Sensores IoT de bajo costo para monitorear la calidad del agua en comunidades rurales.',1,1,1,'evaluado',87.50,'2026-11-23 16:19:51','2026-11-23 16:19:51',NULL),(2,'EcoRuta','App que optimiza rutas de recolección de residuos reciclables.',1,1,1,'evaluado',61.25,'2026-11-23 16:19:51','2026-11-23 16:19:51',NULL);
/*!40000 ALTER TABLE `proyectos` ENABLE KEYS */;
UNLOCK TABLES;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_proyectos_bu` BEFORE UPDATE ON `proyectos` FOR EACH ROW BEGIN
  IF NEW.grupo_id <> OLD.grupo_id
     AND EXISTS (SELECT 1 FROM proyecto_estudiantes WHERE proyecto_id = OLD.id) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'El proyecto ya tiene integrantes: no se puede cambiar de grupo';
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;

--
-- Table structure for table `resultados`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `resultados` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `evento_id` bigint NOT NULL,
  `proyecto_id` bigint NOT NULL,
  `lugar` int DEFAULT NULL COMMENT '1, 2, 3... NULL si es solo mención',
  `mencion` varchar(150) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `publicado_en` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_resultados_evento_lugar` (`evento_id`,`lugar`),
  KEY `idx_resultados_proyecto` (`proyecto_id`,`evento_id`),
  CONSTRAINT `fk_resultados_evento` FOREIGN KEY (`evento_id`) REFERENCES `eventos` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_resultados_proyecto` FOREIGN KEY (`proyecto_id`, `evento_id`) REFERENCES `proyectos` (`id`, `evento_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_resultados_contenido` CHECK (((`lugar` is not null) or (`mencion` is not null))),
  CONSTRAINT `chk_resultados_lugar` CHECK (((`lugar` is null) or (`lugar` >= 1)))
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `resultados`
--

LOCK TABLES `resultados` WRITE;
/*!40000 ALTER TABLE `resultados` DISABLE KEYS */;
INSERT INTO `resultados` VALUES (1,1,1,1,NULL,'2026-11-23 16:19:51'),(2,1,2,2,'Mención a la idea social','2026-11-23 16:19:51');
/*!40000 ALTER TABLE `resultados` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `rol_permisos`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `rol_permisos` (
  `rol_id` int NOT NULL,
  `permiso_id` int NOT NULL,
  PRIMARY KEY (`rol_id`,`permiso_id`),
  KEY `idx_rol_permisos_permiso` (`permiso_id`),
  CONSTRAINT `fk_rol_permisos_permisos` FOREIGN KEY (`permiso_id`) REFERENCES `permisos` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT `fk_rol_permisos_roles` FOREIGN KEY (`rol_id`) REFERENCES `roles` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `rol_permisos`
--

LOCK TABLES `rol_permisos` WRITE;
/*!40000 ALTER TABLE `rol_permisos` DISABLE KEYS */;
INSERT INTO `rol_permisos` VALUES (1,1),(1,2),(1,3),(2,3),(1,4),(2,4),(1,5),(2,5),(1,6),(4,6),(1,7),(2,7),(1,8),(2,8),(1,9),(3,9),(1,10),(2,10),(1,11),(2,11);
/*!40000 ALTER TABLE `rol_permisos` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `roles`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `roles` (
  `id` int NOT NULL AUTO_INCREMENT,
  `nombre` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `descripcion` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_roles_nombre` (`nombre`)
) ENGINE=InnoDB AUTO_INCREMENT=5 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `roles`
--

LOCK TABLES `roles` WRITE;
/*!40000 ALTER TABLE `roles` DISABLE KEYS */;
INSERT INTO `roles` VALUES (1,'administrador','Gestión total del sistema','2026-11-23 22:15:34','2026-11-23 22:15:34'),(2,'organizador','Gestiona eventos, convocatorias, rúbricas y asignaciones','2026-11-23 22:15:34','2026-11-23 22:15:34'),(3,'evaluador','Evalúa los proyectos que tiene asignados','2026-11-23 22:15:34','2026-11-23 22:15:34'),(4,'estudiante','Registra y gestiona los proyectos de su equipo','2026-11-23 22:15:34','2026-11-23 22:15:34');
/*!40000 ALTER TABLE `roles` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `rubricas`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `rubricas` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `evento_id` bigint NOT NULL,
  `fase` enum('preseleccion','final') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'final',
  `nombre` varchar(150) COLLATE utf8mb4_unicode_ci NOT NULL,
  `descripcion` text COLLATE utf8mb4_unicode_ci,
  `total_ponderacion` decimal(5,2) NOT NULL DEFAULT '100.00',
  `estado` enum('borrador','publicada','bloqueada') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'borrador' COMMENT 'borrador: editable · publicada: lista para evaluar · bloqueada: ya tiene evaluaciones',
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_rubricas_evento_fase` (`evento_id`,`fase`),
  UNIQUE KEY `uq_rubricas_id_evento` (`id`,`evento_id`),
  CONSTRAINT `fk_rubricas_eventos` FOREIGN KEY (`evento_id`) REFERENCES `eventos` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_rubricas_total` CHECK (((`total_ponderacion` > 0) and (`total_ponderacion` <= 100)))
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `rubricas`
--

LOCK TABLES `rubricas` WRITE;
/*!40000 ALTER TABLE `rubricas` DISABLE KEYS */;
INSERT INTO `rubricas` VALUES (1,1,'final','Rúbrica final Expo PEI 2026','Evaluación final de los proyectos.',100.00,'bloqueada','2026-11-23 16:19:51','2026-11-23 16:19:51');
/*!40000 ALTER TABLE `rubricas` ENABLE KEYS */;
UNLOCK TABLES;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;
/*!50003 SET character_set_client  = utf8mb4 */ ;
/*!50003 SET character_set_results = utf8mb4 */ ;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;
DELIMITER ;;
/*!50003 CREATE*/ /*!50003 TRIGGER `trg_rubricas_bu` BEFORE UPDATE ON `rubricas` FOR EACH ROW BEGIN
  DECLARE v_suma DECIMAL(7,2);
  IF OLD.estado = 'bloqueada' AND NEW.estado <> 'bloqueada' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La rubrica ya tiene evaluaciones y no puede desbloquearse';
  END IF;
  IF OLD.estado <> 'borrador' AND NEW.total_ponderacion <> OLD.total_ponderacion THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'No se puede cambiar la ponderacion total de una rubrica publicada';
  END IF;
  IF OLD.estado = 'borrador' AND NEW.estado = 'bloqueada' THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Una rubrica en borrador debe publicarse antes de bloquearse';
  END IF;
  IF OLD.estado = 'borrador' AND NEW.estado = 'publicada' THEN
    SELECT IFNULL(SUM(ponderacion), 0) INTO v_suma FROM criterios_evaluacion WHERE rubrica_id = NEW.id;
    IF v_suma <> NEW.total_ponderacion THEN
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La suma de ponderaciones de los criterios no coincide con total_ponderacion';
    END IF;
  END IF;
END */;;
DELIMITER ;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;
/*!50003 SET character_set_client  = @saved_cs_client */ ;
/*!50003 SET character_set_results = @saved_cs_results */ ;
/*!50003 SET collation_connection  = @saved_col_connection */ ;

--
-- Table structure for table `sesiones_evaluador`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sesiones_evaluador` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `usuario_id` bigint NOT NULL,
  `evento_id` bigint NOT NULL,
  `token_hash` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `expira_en` datetime NOT NULL,
  `revocado` tinyint(1) NOT NULL DEFAULT '0',
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_sesiones_evaluador_hash` (`token_hash`),
  KEY `idx_sesiones_evaluador_usuario` (`usuario_id`),
  KEY `idx_sesiones_evaluador_evento` (`evento_id`),
  KEY `idx_sesiones_evaluador_expira` (`expira_en`),
  CONSTRAINT `fk_sesiones_evaluador_eventos` FOREIGN KEY (`evento_id`) REFERENCES `eventos` (`id`) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT `fk_sesiones_evaluador_usuarios` FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `sesiones_evaluador`
--

LOCK TABLES `sesiones_evaluador` WRITE;
/*!40000 ALTER TABLE `sesiones_evaluador` DISABLE KEYS */;
/*!40000 ALTER TABLE `sesiones_evaluador` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `tokens_recuperacion`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `tokens_recuperacion` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `usuario_id` bigint NOT NULL,
  `token_hash` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `expira_en` datetime NOT NULL,
  `usado_en` datetime DEFAULT NULL,
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_tokens_recuperacion_hash` (`token_hash`),
  KEY `idx_tokens_recuperacion_usuario` (`usuario_id`),
  KEY `idx_tokens_recuperacion_expira` (`expira_en`),
  CONSTRAINT `fk_tokens_recuperacion_usuarios` FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `tokens_recuperacion`
--

LOCK TABLES `tokens_recuperacion` WRITE;
/*!40000 ALTER TABLE `tokens_recuperacion` DISABLE KEYS */;
/*!40000 ALTER TABLE `tokens_recuperacion` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `tokens_refresh`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `tokens_refresh` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `usuario_id` bigint NOT NULL,
  `token_hash` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `expira_en` datetime NOT NULL,
  `revocado` tinyint(1) NOT NULL DEFAULT '0',
  `creado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_tokens_refresh_hash` (`token_hash`),
  KEY `idx_tokens_refresh_usuario` (`usuario_id`),
  KEY `idx_tokens_refresh_expira` (`expira_en`),
  CONSTRAINT `fk_tokens_refresh_usuarios` FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `tokens_refresh`
--

LOCK TABLES `tokens_refresh` WRITE;
/*!40000 ALTER TABLE `tokens_refresh` DISABLE KEYS */;
/*!40000 ALTER TABLE `tokens_refresh` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `usuarios`
--

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `usuarios` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `nombre` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `apellido` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `email` varchar(150) COLLATE utf8mb4_unicode_ci NOT NULL,
  `password_hash` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `rol_id` int NOT NULL,
  `activo` tinyint(1) NOT NULL DEFAULT '1',
  `intentos_fallidos` int NOT NULL DEFAULT '0',
  `bloqueado_hasta` datetime DEFAULT NULL,
  `ultimo_acceso` datetime DEFAULT NULL,
  `email_verificado_en` datetime DEFAULT NULL,
  `debe_cambiar_password` tinyint(1) NOT NULL DEFAULT '0',
  `fecha_creacion` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_usuarios_email` (`email`),
  KEY `idx_usuarios_rol_activo` (`rol_id`,`activo`),
  CONSTRAINT `fk_usuarios_roles` FOREIGN KEY (`rol_id`) REFERENCES `roles` (`id`) ON DELETE RESTRICT ON UPDATE CASCADE,
  CONSTRAINT `chk_usuarios_intentos` CHECK ((`intentos_fallidos` >= 0))
) ENGINE=InnoDB AUTO_INCREMENT=8 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `usuarios`
--

LOCK TABLES `usuarios` WRITE;
/*!40000 ALTER TABLE `usuarios` DISABLE KEYS */;
INSERT INTO `usuarios` VALUES (1,'Admin','PEI','admin@pei.demo','$2b$10$ihAWU1NL5bapfxoTiQou..W8pf4nJa3TzFKqX0zUpr8h9rHGwDtwa',1,1,0,NULL,NULL,'2026-11-23 16:19:51',0,'2026-11-23 16:19:51','2026-11-23 16:19:51'),(2,'Laura','Méndez','organizador@pei.demo','$2b$10$ihAWU1NL5bapfxoTiQou..W8pf4nJa3TzFKqX0zUpr8h9rHGwDtwa',2,1,0,NULL,NULL,'2026-11-23 16:19:51',0,'2026-11-23 16:19:51','2026-11-23 16:19:51'),(3,'Roberto','Sánchez','evaluador1@pei.demo','$2b$10$ihAWU1NL5bapfxoTiQou..W8pf4nJa3TzFKqX0zUpr8h9rHGwDtwa',3,1,0,NULL,NULL,'2026-11-23 16:19:51',0,'2026-11-23 16:19:51','2026-11-23 16:19:51'),(4,'Patricia','Ruiz','evaluador2@pei.demo','$2b$10$ihAWU1NL5bapfxoTiQou..W8pf4nJa3TzFKqX0zUpr8h9rHGwDtwa',3,1,0,NULL,NULL,'2026-11-23 16:19:51',0,'2026-11-23 16:19:51','2026-11-23 16:19:51'),(5,'Andrea','López','estudiante1@pei.demo','$2b$10$ihAWU1NL5bapfxoTiQou..W8pf4nJa3TzFKqX0zUpr8h9rHGwDtwa',4,1,0,NULL,NULL,'2026-11-23 16:19:51',0,'2026-11-23 16:19:51','2026-11-23 16:19:51'),(6,'Carlos','Hernández','estudiante2@pei.demo','$2b$10$ihAWU1NL5bapfxoTiQou..W8pf4nJa3TzFKqX0zUpr8h9rHGwDtwa',4,1,0,NULL,NULL,'2026-11-23 16:19:51',0,'2026-11-23 16:19:51','2026-11-23 16:19:51'),(7,'Mariana','Torres','estudiante3@pei.demo','$2b$10$ihAWU1NL5bapfxoTiQou..W8pf4nJa3TzFKqX0zUpr8h9rHGwDtwa',4,1,0,NULL,NULL,'2026-11-23 16:19:51',0,'2026-11-23 16:19:51','2026-11-23 16:19:51');
/*!40000 ALTER TABLE `usuarios` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Dumping events for database 'pei_db'
--
/*!50106 SET @save_time_zone= @@TIME_ZONE */ ;
DELIMITER ;;
/*!50003 SET @saved_cs_client      = @@character_set_client */ ;;
/*!50003 SET @saved_cs_results     = @@character_set_results */ ;;
/*!50003 SET @saved_col_connection = @@collation_connection */ ;;
/*!50003 SET character_set_client  = utf8mb4 */ ;;
/*!50003 SET character_set_results = utf8mb4 */ ;;
/*!50003 SET collation_connection  = utf8mb4_0900_ai_ci */ ;;
/*!50003 SET @saved_sql_mode       = @@sql_mode */ ;;
/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION' */ ;;
/*!50003 SET @saved_time_zone      = @@time_zone */ ;;
/*!50003 SET time_zone             = '+00:00' */ ;;
/*!50106 CREATE*/ /*!50106 EVENT `ev_limpiar_tokens` ON SCHEDULE EVERY 1 DAY STARTS '2026-11-23 22:15:34' ON COMPLETION NOT PRESERVE ENABLE DO BEGIN
  DELETE FROM tokens_refresh      WHERE expira_en < NOW() - INTERVAL 7 DAY;
  DELETE FROM tokens_recuperacion WHERE expira_en < NOW() - INTERVAL 7 DAY;
  DELETE FROM sesiones_evaluador  WHERE expira_en < NOW() - INTERVAL 7 DAY;
END */ ;;
/*!50003 SET time_zone             = @saved_time_zone */ ;;
/*!50003 SET sql_mode              = @saved_sql_mode */ ;;
/*!50003 SET character_set_client  = @saved_cs_client */ ;;
/*!50003 SET character_set_results = @saved_cs_results */ ;;
/*!50003 SET collation_connection  = @saved_col_connection */ ;;
DELIMITER ;
/*!50106 SET TIME_ZONE= @save_time_zone */ ;

--
-- Dumping routines for database 'pei_db'
--
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

