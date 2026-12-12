package com.loanly.repository;

import java.util.List;
import org.springframework.data.jpa.repository.JpaRepository;
import com.loanly.model.LoanApplication;
import com.loanly.model.LoanStatus;

public interface ApplicationRepository extends JpaRepository<LoanApplication, Long> {
    List<LoanApplication> findByApplicantIdOrderByCreatedAtDesc(Long applicantId);
    List<LoanApplication> findByStatusOrderByCreatedAtDesc(LoanStatus status);
    List<LoanApplication> findAllByOrderByCreatedAtDesc();
    long countByApplicantIdAndStatusIn(Long applicantId, List<LoanStatus> statuses);
}
