package com.loanly.dto;

import java.math.BigDecimal;
import java.time.Instant;
import com.loanly.model.LoanStatus;

public record ApplicationResponse(Long id, Long applicantId, String applicantName, Long productId,
                                  String productName, BigDecimal amount, int tenureMonths,
                                  BigDecimal monthlyIncome, String employmentType, String purpose,
                                  LoanStatus status, BigDecimal emi, String officerComment,
                                  Instant createdAt, Instant decidedAt) { }
