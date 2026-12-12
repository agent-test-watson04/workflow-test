package com.loanly;

import com.loanly.model.Role;
import com.loanly.repository.ProductRepository;
import com.loanly.repository.UserRepository;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.TestPropertySource;

import static org.assertj.core.api.Assertions.assertThat;

@SpringBootTest
@ActiveProfiles("demo")
@TestPropertySource(properties = "spring.datasource.url=jdbc:h2:mem:demo-seed-${random.uuid};DB_CLOSE_DELAY=-1")
class DemoDataTest {
    @Autowired UserRepository users;
    @Autowired ProductRepository products;
    @Autowired PasswordEncoder passwords;

    @Test void seedsOnlyDemoWithEncodedPasswordsAndProducts() {
        assertThat(users.count()).isEqualTo(3);
        assertThat(products.count()).isEqualTo(2);
        var applicant = users.findByEmailIgnoreCase("applicant@loanly.local").orElseThrow();
        assertThat(applicant.role).isEqualTo(Role.APPLICANT);
        assertThat(passwords.matches("Applicant123!", applicant.password)).isTrue();
        assertThat(applicant.password).doesNotContain("Applicant123!");
    }
}
