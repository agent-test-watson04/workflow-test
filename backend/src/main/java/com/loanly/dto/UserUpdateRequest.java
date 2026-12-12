package com.loanly.dto;

import com.loanly.model.Role;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;

public record UserUpdateRequest(@NotBlank @Size(max = 120) String name, @NotNull Role role) { }
