package com.loanly.dto;

import java.math.BigDecimal;

public record ProductResponse(Long id, String name, BigDecimal minAmount, BigDecimal maxAmount,
                              BigDecimal interestRate, int minTenureMonths, int maxTenureMonths,
                              boolean active) { }
