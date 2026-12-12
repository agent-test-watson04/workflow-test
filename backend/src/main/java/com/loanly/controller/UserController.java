package com.loanly.controller;

import com.loanly.dto.*;
import com.loanly.mapper.LoanMapper;
import com.loanly.model.User;
import com.loanly.repository.UserRepository;
import jakarta.validation.Valid;
import java.util.List;
import org.springframework.http.HttpStatus;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/users")
public class UserController {
    private final UserRepository users;
    public UserController(UserRepository users) { this.users = users; }
    @GetMapping
    @Transactional(readOnly = true)
    public List<UserResponse> list() { return users.findAll().stream().map(LoanMapper::user).toList(); }
    @PutMapping("/{id}")
    @Transactional
    public UserResponse update(@PathVariable Long id, @Valid @RequestBody UserUpdateRequest request) {
        User user = users.findById(id).orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        user.name = request.name().trim(); user.role = request.role();
        return LoanMapper.user(user);
    }
}
