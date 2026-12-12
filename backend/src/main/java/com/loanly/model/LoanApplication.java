package com.loanly.model;

import java.math.BigDecimal;
import java.time.Instant;
import jakarta.persistence.*;

@Entity
@Table(name = "loan_applications")
public class LoanApplication {
    @Id @GeneratedValue(strategy = GenerationType.IDENTITY)
    public Long id;
    @ManyToOne(optional = false)
    @JoinColumn(name = "applicant_id")
    public User applicant;
    @ManyToOne(optional = false)
    @JoinColumn(name = "product_id")
    public LoanProduct product;
    @Column(nullable = false)
    public BigDecimal amount;
    @Column(name = "tenure_months", nullable = false)
    public int tenureMonths;
    @Column(name = "monthly_income", nullable = false)
    public BigDecimal monthlyIncome;
    @Column(name = "employment_type", nullable = false)
    public String employmentType;
    @Column(nullable = false)
    public String purpose;
    @Enumerated(EnumType.STRING)
    @Column(nullable = false)
    public LoanStatus status;
    @Column(nullable = false)
    public BigDecimal emi;
    @Column(name = "officer_comment")
    public String officerComment;
    @Column(name = "created_at", nullable = false)
    public Instant createdAt;
    @Column(name = "decided_at")
    public Instant decidedAt;
    @Version
    public long version;

    protected LoanApplication() { }

    public LoanApplication(User applicant) {
        this.applicant = applicant;
        this.status = LoanStatus.DRAFT;
        this.createdAt = Instant.now();
    }
}
