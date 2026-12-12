package com.loanly.dto;

import java.math.BigDecimal;
import java.time.LocalDate;

public record ScheduleResponse(int installment, LocalDate dueDate, BigDecimal principal,
                               BigDecimal interest, BigDecimal balance, boolean paid) { }
