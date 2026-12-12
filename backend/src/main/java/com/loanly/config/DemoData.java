package com.loanly.config;

import java.math.BigDecimal;
import com.loanly.model.*;
import com.loanly.repository.*;
import org.springframework.boot.CommandLineRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.security.crypto.password.PasswordEncoder;

@Configuration
@Profile("demo")
public class DemoData {
    @Bean
    CommandLineRunner demoAccounts(UserRepository users, ProductRepository products, PasswordEncoder encoder) {
        return args -> {
            seed(users, encoder, "applicant@loanly.local", "Applicant", "Applicant123!", Role.APPLICANT);
            seed(users, encoder, "officer@loanly.local", "Loan Officer", "Officer123!", Role.OFFICER);
            seed(users, encoder, "admin@loanly.local", "Administrator", "Admin123!", Role.ADMIN);
            if (products.count() == 0) {
                products.save(new LoanProduct("Personal Loan", new BigDecimal("10000"), new BigDecimal("1000000"),
                        new BigDecimal("11.5"), 6, 60, true));
                products.save(new LoanProduct("Home Improvement", new BigDecimal("50000"), new BigDecimal("2500000"),
                        new BigDecimal("9.5"), 12, 120, true));
            }
        };
    }

    private void seed(UserRepository users, PasswordEncoder encoder, String email, String name, String password, Role role) {
        if (!users.existsByEmailIgnoreCase(email)) users.save(new User(name, email, encoder.encode(password), role));
    }
}
