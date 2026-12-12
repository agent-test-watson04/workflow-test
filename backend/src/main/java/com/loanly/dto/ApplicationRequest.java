package com.loanly.dto;

import java.math.BigDecimal;
import jakarta.validation.constraints.*;

public record ApplicationRequest(@NotNull Long productId, @NotNull @DecimalMin("0.01") @Digits(integer = 14, fraction = 2) BigDecimal amount,
                                 @Min(1) int tenureMonths, @NotNull @DecimalMin("0.01") @Digits(integer = 14, fraction = 2) BigDecimal monthlyIncome,
                                 @NotBlank @Size(max = 80) String employmentType, @NotBlank @Size(max = 1000) String purpose) { }
