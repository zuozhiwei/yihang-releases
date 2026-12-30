CREATE TABLE books (
    id INTEGER PRIMARY KEY,
    title TEXT NOT NULL,
    stock INTEGER NOT NULL CHECK (stock >= 0)
);
-- 夹具故意少录入两本数据库入门的库存。
INSERT INTO books (id, title, stock) VALUES
    (1, '数据库入门', 1),
    (2, 'Java 实践', 0);
