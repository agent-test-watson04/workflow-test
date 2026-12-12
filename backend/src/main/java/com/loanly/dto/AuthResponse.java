package com.loanly.dto;

public record AuthResponse(String token, UserResponse user) { }
