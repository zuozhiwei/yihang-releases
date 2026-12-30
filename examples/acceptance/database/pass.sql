CREATE TABLE books (
    id INTEGER PRIMARY KEY,
    title TEXT NOT NULL,
    stock INTEGER NOT NULL CHECK (stock >= 0)
);
INSERT INTO books (id, title, stock) VALUES
    (1, '数据库入门', 3),
    (2, 'Java 实践', 0);
