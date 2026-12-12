package com.loanly.mapper;

import com.loanly.dto.*;
import com.loanly.model.*;

public final class LoanMapper {
    private LoanMapper() { }

    public static UserResponse user(User user) {
        return new UserResponse(user.id, user.name, user.email, user.role);
    }

    public static ProductResponse product(LoanProduct product) {
        return new ProductResponse(product.id, product.name, product.minAmount, product.maxAmount,
                product.interestRate, product.minTenureMonths, product.maxTenureMonths, product.active);
    }

    public static ApplicationResponse application(LoanApplication loan) {
        return new ApplicationResponse(loan.id, loan.applicant.id, loan.applicant.name,
                loan.product.id, loan.product.name, loan.amount, loan.tenureMonths,
                loan.monthlyIncome, loan.employmentType, loan.purpose, loan.status,
                loan.emi, loan.officerComment, loan.createdAt, loan.decidedAt);
    }

    public static ScheduleResponse schedule(RepaymentSchedule row) {
        return new ScheduleResponse(row.installment, row.dueDate, row.principal,
                row.interest, row.balance, row.paid);
    }
}
