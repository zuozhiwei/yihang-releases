SELECT b.title, COUNT(l.id) AS loan_count
FROM books b LEFT JOIN loans l ON b.id = l.book_id
GROUP BY b.id, b.title
ORDER BY b.id;
