package com.loanly.dto;

import java.math.BigDecimal;

public record EmiResponse(BigDecimal emi, BigDecimal totalInterest) { }
