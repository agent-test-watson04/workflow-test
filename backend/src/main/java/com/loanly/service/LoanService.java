package com.loanly.service;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.Instant;
import java.time.LocalDate;
import java.time.YearMonth;
import java.time.ZoneOffset;
import java.util.List;
import com.loanly.dto.*;
import com.loanly.mapper.LoanMapper;
import com.loanly.model.*;
import com.loanly.repository.*;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
@Transactional
public class LoanService {
    private final ApplicationRepository applications;
    private final ProductRepository products;
    private final UserRepository users;
    private final ScheduleRepository schedules;
    public LoanService(ApplicationRepository applications, ProductRepository products, UserRepository users, ScheduleRepository schedules) {
        this.applications = applications; this.products = products; this.users = users; this.schedules = schedules;
    }
    private ResponseStatusException bad(String message) { return new ResponseStatusException(HttpStatus.BAD_REQUEST, message); }
    private LoanProduct product(Long id) { return products.findById(id).orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "Product not found")); }
    private User user(String email) { return users.findByEmailIgnoreCase(email).orElseThrow(() -> new ResponseStatusException(HttpStatus.UNAUTHORIZED)); }
    private LoanApplication loan(Long id) { return applications.findById(id).orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "Application not found")); }
    private LoanApplication visible(Long id, String email) {
        LoanApplication loan = loan(id);
        User actor = user(email);
        if (actor.role != Role.OFFICER && !loan.applicant.id.equals(actor.id)) throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Application not found");
        return loan;
    }
    private LoanProduct validProduct(Long id, BigDecimal amount, int months) {
        LoanProduct p = product(id);
        if (!p.active || amount == null || amount.compareTo(p.minAmount) < 0 || amount.compareTo(p.maxAmount) > 0
                || months < p.minTenureMonths || months > p.maxTenureMonths) throw bad("Amount or term outside active product limits");
        return p;
    }
    public EmiResponse preview(EmiRequest request) {
        LoanProduct p = validProduct(request.productId(), request.amount(), request.tenureMonths());
        BigDecimal emi = emi(request.amount(), p.interestRate, request.tenureMonths());
        return new EmiResponse(emi, emi.multiply(BigDecimal.valueOf(request.tenureMonths())).subtract(request.amount()).max(BigDecimal.ZERO).setScale(2, RoundingMode.HALF_UP));
    }
    public static BigDecimal emi(BigDecimal principal, BigDecimal annualRate, int months) {
        if (principal == null || principal.signum() <= 0 || annualRate == null || annualRate.signum() < 0 || months < 1) throw new IllegalArgumentException("Invalid loan terms");
        double monthlyRate = annualRate.doubleValue() / 1200d;
        double payment = monthlyRate == 0 ? principal.doubleValue() / months
                : principal.doubleValue() * monthlyRate / (1 - Math.pow(1 + monthlyRate, -months));
        return BigDecimal.valueOf(payment).setScale(2, RoundingMode.HALF_UP);
    }
    private void apply(LoanApplication loan, ApplicationRequest request) {
        loan.product = validProduct(request.productId(), request.amount(), request.tenureMonths());
        loan.amount = request.amount(); loan.tenureMonths = request.tenureMonths();
        loan.monthlyIncome = request.monthlyIncome(); loan.employmentType = request.employmentType(); loan.purpose = request.purpose();
        loan.emi = emi(loan.amount, loan.product.interestRate, loan.tenureMonths);
    }
    public ApplicationResponse create(String email, ApplicationRequest request) {
        LoanApplication loan = new LoanApplication(user(email)); apply(loan, request);
        return LoanMapper.application(applications.save(loan));
    }
    public ApplicationResponse update(Long id, String email, ApplicationRequest request) {
        LoanApplication loan = visible(id, email);
        if (loan.status != LoanStatus.DRAFT || !loan.applicant.id.equals(user(email).id)) throw bad("Only your draft can be edited");
        apply(loan, request); return LoanMapper.application(loan);
    }
    public ApplicationResponse submit(Long id, String email) {
        LoanApplication loan = visible(id, email);
        if (loan.status != LoanStatus.DRAFT || !loan.applicant.id.equals(user(email).id)) throw bad("Only your draft can be submitted");
        validProduct(loan.product.id, loan.amount, loan.tenureMonths);
        // Serialize submissions per applicant so two drafts cannot both pass the active-loan check.
        users.lockById(loan.applicant.id).orElseThrow();
        // An active application is one submitted or under review, not an approved loan.
        boolean duplicate = applications.countByApplicantIdAndStatusIn(loan.applicant.id,
                List.of(LoanStatus.SUBMITTED, LoanStatus.UNDER_REVIEW)) > 0;
        if (duplicate || loan.emi.compareTo(loan.monthlyIncome.multiply(new BigDecimal("0.50"))) > 0) {
            loan.status = LoanStatus.REJECTED;
            loan.officerComment = duplicate ? "Another application is already active." : "Monthly payment exceeds 50% of monthly income.";
            loan.decidedAt = Instant.now();
        } else loan.status = LoanStatus.SUBMITTED;
        return LoanMapper.application(loan);
    }
    @Transactional(readOnly = true) public List<ApplicationResponse> mine(String email) {
        return applications.findByApplicantIdOrderByCreatedAtDesc(user(email).id).stream().map(LoanMapper::application).toList();
    }
    @Transactional(readOnly = true) public List<ApplicationResponse> queue(LoanStatus status) {
        return (status == null ? applications.findAllByOrderByCreatedAtDesc() : applications.findByStatusOrderByCreatedAtDesc(status)).stream().map(LoanMapper::application).toList();
    }
    @Transactional(readOnly = true) public ApplicationResponse detail(Long id, String email) { return LoanMapper.application(visible(id, email)); }
    public ApplicationResponse decision(Long id, String email, String action, String comment) {
        if (user(email).role != Role.OFFICER) throw new ResponseStatusException(HttpStatus.FORBIDDEN);
        LoanApplication loan = loan(id);
        if (comment == null || comment.isBlank()) throw bad("A comment is required");
        switch (action) {
            case "review" -> {
                if (loan.status != LoanStatus.SUBMITTED) throw bad("Only submitted applications can enter review");
                loan.status = LoanStatus.UNDER_REVIEW;
            }
            case "approve", "reject" -> {
                if (loan.status != LoanStatus.UNDER_REVIEW) throw bad("Only applications under review can be decided");
                loan.status = action.equals("approve") ? LoanStatus.APPROVED : LoanStatus.REJECTED;
                loan.decidedAt = Instant.now();
                if (loan.status == LoanStatus.APPROVED) createSchedule(loan);
            }
            default -> throw bad("Unknown decision");
        }
        loan.officerComment = comment.trim();
        return LoanMapper.application(loan);
    }
    private void createSchedule(LoanApplication loan) {
        BigDecimal balance = loan.amount.setScale(2, RoundingMode.HALF_UP);
        LocalDate approved = loan.decidedAt.atZone(ZoneOffset.UTC).toLocalDate();
        for (int n = 1; n <= loan.tenureMonths; n++) {
            BigDecimal interest = balance.multiply(loan.product.interestRate).divide(BigDecimal.valueOf(1200), 2, RoundingMode.HALF_UP);
            BigDecimal principal = n == loan.tenureMonths ? balance : loan.emi.subtract(interest).max(BigDecimal.ZERO).min(balance);
            balance = balance.subtract(principal);
            LocalDate due = anniversary(approved, n);
            schedules.save(new RepaymentSchedule(loan, n, due, principal, interest, balance));
        }
    }
    public static LocalDate anniversary(LocalDate approval, int months) {
        YearMonth month = YearMonth.from(approval).plusMonths(months);
        return month.atDay(Math.min(approval.getDayOfMonth(), month.lengthOfMonth()));
    }
    @Transactional(readOnly = true) public List<ScheduleResponse> schedule(Long id, String email) {
        LoanApplication loan = visible(id, email);
        if (loan.status != LoanStatus.APPROVED) throw bad("Schedule is available only for approved loans");
        return schedules.findByApplicationIdOrderByInstallment(id).stream().map(LoanMapper::schedule).toList();
    }
}
