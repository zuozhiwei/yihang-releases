CREATE TABLE books (
  id INT PRIMARY KEY,
  title VARCHAR(100) NOT NULL
) ENGINE=InnoDB;

CREATE TABLE loans (
  id INT PRIMARY KEY,
  book_id INT NOT NULL,
  FOREIGN KEY (book_id) REFERENCES books(id)
) ENGINE=InnoDB;

INSERT INTO books (id, title) VALUES
  (1, '数据库入门'),
  (2, 'Java 实践');
INSERT INTO loans (id, book_id) VALUES
  (1, 1),
  (2, 1);
