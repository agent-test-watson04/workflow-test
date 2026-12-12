package com.loanly.dto;

import java.math.BigDecimal;
import jakarta.validation.constraints.*;

public record ProductRequest(@NotBlank @Size(max = 120) String name, @NotNull @DecimalMin("0.01") @Digits(integer = 14, fraction = 2) BigDecimal minAmount,
                             @NotNull @DecimalMin("0.01") @Digits(integer = 14, fraction = 2) BigDecimal maxAmount,
                             @NotNull @DecimalMin("0.0") @DecimalMax("100.0") BigDecimal interestRate,
                             @Min(1) int minTenureMonths, @Min(1) int maxTenureMonths,
                             boolean active) { }
