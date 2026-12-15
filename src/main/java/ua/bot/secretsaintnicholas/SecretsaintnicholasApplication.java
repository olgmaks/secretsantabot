package ua.bot.secretsaintnicholas;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@SpringBootApplication
@RestController
public class SecretsaintnicholasApplication {

    @GetMapping("/health")
    public String helth() {
        return "OK";
    }
    public static void main(String[] args) {
        System.setProperty("jdk.tls.client.protocols", "TLSv1.2");
        SpringApplication.run(SecretsaintnicholasApplication.class, args);
    }

}
