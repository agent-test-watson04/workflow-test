package com.loanly.dto;

import jakarta.validation.constraints.*;

public record RegisterRequest(@NotBlank @Size(max = 120) String name, @Email @NotBlank @Size(max = 255) String email,
                              @NotBlank @Size(min = 8) String password) { }
