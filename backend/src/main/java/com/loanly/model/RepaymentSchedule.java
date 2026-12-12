package com.loanly.model;

import java.math.BigDecimal;
import java.time.LocalDate;
import jakarta.persistence.*;

@Entity
@Table(name = "repayment_schedules")
public class RepaymentSchedule {
    @Id @GeneratedValue(strategy = GenerationType.IDENTITY)
    public Long id;
    @ManyToOne(optional = false)
    @JoinColumn(name = "application_id")
    public LoanApplication application;
    @Column(nullable = false)
    public int installment;
    @Column(name = "due_date", nullable = false)
    public LocalDate dueDate;
    @Column(nullable = false)
    public BigDecimal principal;
    @Column(nullable = false)
    public BigDecimal interest;
    @Column(nullable = false)
    public BigDecimal balance;
    @Column(nullable = false)
    public boolean paid;

    protected RepaymentSchedule() { }

    public RepaymentSchedule(LoanApplication application, int installment, LocalDate dueDate,
                             BigDecimal principal, BigDecimal interest, BigDecimal balance) {
        this.application = application;
        this.installment = installment;
        this.dueDate = dueDate;
        this.principal = principal;
        this.interest = interest;
        this.balance = balance;
    }
}
