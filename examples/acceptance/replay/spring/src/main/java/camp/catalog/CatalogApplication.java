package camp.catalog;

import java.util.List;
import java.util.Map;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@SpringBootApplication
@RestController
public class CatalogApplication {
    public static void main(String[] args) {
        SpringApplication.run(CatalogApplication.class, args);
    }

    public record Book(int id, String title, int stock) {}
    public record Page(List<Book> items, int page, int size, int total) {}

    private final List<Book> books = List.of(
        new Book(1, "数据库入门", 3),
        new Book(2, "Java 实践", 0)
    );

    @GetMapping("/api/health")
    public Map<String, String> health() {
        return Map.of("status", "ok");
    }

    @GetMapping("/api/books")
    public Page list(@RequestParam(defaultValue = "") String keyword,
                     @RequestParam(defaultValue = "1") int page,
                     @RequestParam(defaultValue = "10") int size) {
        if (page < 1 || size < 1) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST);
        }
        List<Book> matches = books.stream()
            .filter(book -> book.title().contains(keyword))
            .toList();
        List<Book> items = matches.stream()
            .skip((long) (page - 1) * size)
            .limit(size)
            .toList();
        return new Page(items, page, size, matches.size());
    }
}
