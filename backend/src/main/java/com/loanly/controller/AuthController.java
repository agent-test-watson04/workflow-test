package com.loanly.controller;

import com.loanly.dto.*;
import com.loanly.mapper.LoanMapper;
import com.loanly.model.*;
import com.loanly.repository.UserRepository;
import io.jsonwebtoken.Jwts;
import jakarta.validation.Valid;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.Date;
import java.util.Locale;
import javax.crypto.SecretKey;
import org.springframework.http.HttpStatus;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/auth")
public class AuthController {
    private final UserRepository users;
    private final PasswordEncoder passwords;
    private final SecretKey key;
    public AuthController(UserRepository users, PasswordEncoder passwords, SecretKey key) {
        this.users = users; this.passwords = passwords; this.key = key;
    }
    private AuthResponse response(User user) {
        String token = Jwts.builder().subject(user.email).issuedAt(Date.from(Instant.now()))
                .expiration(Date.from(Instant.now().plus(8, ChronoUnit.HOURS))).signWith(key).compact();
        return new AuthResponse(token, LoanMapper.user(user));
    }
    @PostMapping("/register")
    @ResponseStatus(HttpStatus.CREATED)
    @Transactional
    public AuthResponse register(@Valid @RequestBody RegisterRequest request) {
        String email = request.email().trim().toLowerCase(Locale.ROOT);
        if (users.existsByEmailIgnoreCase(email)) throw new ResponseStatusException(HttpStatus.CONFLICT, "Email already registered");
        return response(users.save(new User(request.name().trim(), email, passwords.encode(request.password()), Role.APPLICANT)));
    }
    @PostMapping("/login")
    public AuthResponse login(@Valid @RequestBody LoginRequest request) {
        User user = users.findByEmailIgnoreCase(request.email()).orElseThrow(() -> new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials"));
        if (!passwords.matches(request.password(), user.password)) throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials");
        return response(user);
    }
}
