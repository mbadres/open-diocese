-- create "persons" table
CREATE TABLE `persons` (`id` char(36) NOT NULL, `given_name` varchar(255) NOT NULL, `family_name` varchar(255) NOT NULL, `created_at` datetime(6) NOT NULL, `updated_at` datetime(6) NOT NULL, PRIMARY KEY (`id`), INDEX `person_family_name_given_name` (`family_name`, `given_name`)) CHARSET utf8mb4 COLLATE utf8mb4_bin;
