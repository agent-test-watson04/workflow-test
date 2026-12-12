package com.loanly.dto;

import java.math.BigDecimal;
import jakarta.validation.constraints.*;

public record EmiRequest(@NotNull Long productId, @NotNull @DecimalMin("0.01") @Digits(integer = 14, fraction = 2) BigDecimal amount,
                         @Min(1) int tenureMonths) { }
