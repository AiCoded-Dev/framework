-- A request belongs to the visitor who sent it. Its visitor column holds the visitor's ID, of at
-- most 80 bytes, and compares exactly. name and email are for showing: they may be empty, two
-- visitors may have the same ones, and they change when the visitor's account does, so neither
-- finds a request or is unique.
CREATE TABLE requests (
	id BIGINT AUTO_INCREMENT PRIMARY KEY,
	visitor VARCHAR(80) COLLATE utf8mb4_0900_bin NOT NULL,
	name VARCHAR(256) NOT NULL,
	email VARCHAR(320) NOT NULL,
	email_verified BOOL NOT NULL,
	title VARCHAR(100) NOT NULL,
	details TEXT NOT NULL,
	created DATETIME NOT NULL,
	KEY (visitor)
);
