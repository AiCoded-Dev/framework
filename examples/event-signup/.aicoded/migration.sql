-- A sign-up comes from a visitor who is not signed in, so it has no owner: the organisers read
-- every sign-up, and visitors none.
CREATE TABLE signups (
	id BIGINT AUTO_INCREMENT PRIMARY KEY,
	name VARCHAR(100) NOT NULL,
	email VARCHAR(254) NOT NULL,
	session ENUM('morning', 'afternoon') NOT NULL,
	created DATETIME NOT NULL
);
