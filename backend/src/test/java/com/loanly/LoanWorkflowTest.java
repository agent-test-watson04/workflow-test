package com.loanly;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.loanly.model.*;
import com.loanly.repository.*;
import com.loanly.service.LoanService;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.LocalDate;
import java.time.YearMonth;
import java.time.ZoneOffset;
import java.util.List;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.autoconfigure.web.servlet.AutoConfigureMockMvc;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.MediaType;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.transaction.annotation.Transactional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.*;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.*;

@SpringBootTest
@AutoConfigureMockMvc
@Transactional
class LoanWorkflowTest {
    @Autowired MockMvc mvc;
    @Autowired ObjectMapper json;
    @Autowired UserRepository users;
    @Autowired ProductRepository products;
    @Autowired ApplicationRepository applications;
    @Autowired ScheduleRepository schedules;
    @Autowired PasswordEncoder passwords;
    private Long productId;
    private String applicant;
    private String second;
    private String officer;
    private String admin;

    @BeforeEach void setup() throws Exception {
        users.save(new User("Applicant", "a@example.test", passwords.encode("password123"), Role.APPLICANT));
        users.save(new User("Other", "b@example.test", passwords.encode("password123"), Role.APPLICANT));
        users.save(new User("Officer", "officer@example.test", passwords.encode("password123"), Role.OFFICER));
        users.save(new User("Admin", "admin@example.test", passwords.encode("password123"), Role.ADMIN));
        productId = products.save(new LoanProduct("Test Loan", new BigDecimal("1000"), new BigDecimal("100000"),
                new BigDecimal("12"), 1, 12, true)).id;
        applicant = login("a@example.test"); second = login("b@example.test");
        officer = login("officer@example.test"); admin = login("admin@example.test");
    }
    private String login(String email) throws Exception {
        String body = mvc.perform(post("/api/auth/login").contentType(MediaType.APPLICATION_JSON)
                .content(json.writeValueAsString(new Login(email, "password123")))).andExpect(status().isOk())
                .andReturn().getResponse().getContentAsString();
        return "Bearer " + json.readTree(body).get("token").asText();
    }
    private record Login(String email, String password) { }
    private String application(long income) { return """
            {"productId":%d,"amount":12000,"tenureMonths":12,"monthlyIncome":%d,"employmentType":"SALARIED","purpose":"Home improvements"}
            """.formatted(productId, income); }
    private long create(String token, long income) throws Exception {
        String body = mvc.perform(post("/api/applications").header("Authorization", token)
                .contentType(MediaType.APPLICATION_JSON).content(application(income)))
                .andExpect(status().isCreated()).andExpect(jsonPath("$.status").value("DRAFT"))
                .andReturn().getResponse().getContentAsString();
        return json.readTree(body).get("id").asLong();
    }
    private void transition(long id, String token, String action, String expected) throws Exception {
        mvc.perform(post("/api/applications/{id}/{action}", id, action).header("Authorization", token)
                .contentType(MediaType.APPLICATION_JSON).content("{\"comment\":\"Reviewed case\"}"))
                .andExpect(status().isOk()).andExpect(jsonPath("$.status").value(expected));
    }

    @Test void previewAndValidation() throws Exception {
        assertThat(LoanService.emi(new BigDecimal("12000"), BigDecimal.ZERO, 12)).isEqualByComparingTo("1000.00");
        assertThat(LoanService.anniversary(LocalDate.of(2024, 1, 31), 1)).isEqualTo(LocalDate.of(2024, 2, 29));
        assertThat(LoanService.anniversary(LocalDate.of(2024, 1, 31), 2)).isEqualTo(LocalDate.of(2024, 3, 31));
        mvc.perform(post("/api/loans/emi-preview").contentType(MediaType.APPLICATION_JSON)
                .content("{\"productId\":" + productId + ",\"amount\":12000,\"tenureMonths\":12}"))
                .andExpect(status().isOk()).andExpect(jsonPath("$.emi").isNumber());
        mvc.perform(post("/api/loans/emi-preview").contentType(MediaType.APPLICATION_JSON)
                .content("{\"productId\":" + productId + ",\"amount\":1,\"tenureMonths\":12}"))
                .andExpect(status().isBadRequest()).andExpect(content().contentTypeCompatibleWith("application/problem+json"));
        mvc.perform(post("/api/applications").header("Authorization", applicant).contentType(MediaType.APPLICATION_JSON)
                .content("{}")) .andExpect(status().isBadRequest()).andExpect(content().contentTypeCompatibleWith("application/problem+json"));
    }

    @Test void ownershipPermissionsAndAdminCatalogue() throws Exception {
        long id = create(applicant, 50000);
        mvc.perform(get("/api/applications/{id}", id).header("Authorization", second)).andExpect(status().isNotFound());
        mvc.perform(get("/api/applications/{id}/schedule", id).header("Authorization", second)).andExpect(status().isNotFound());
        mvc.perform(put("/api/applications/{id}", id).header("Authorization", second)
                .contentType(MediaType.APPLICATION_JSON).content(application(50000))).andExpect(status().isNotFound());
        mvc.perform(get("/api/applications").header("Authorization", applicant)).andExpect(status().isForbidden());
        mvc.perform(get("/api/applications/me").header("Authorization", officer)).andExpect(status().isForbidden());
        mvc.perform(get("/api/users").header("Authorization", applicant)).andExpect(status().isForbidden());
        mvc.perform(post("/api/applications/{id}/review", id).header("Authorization", applicant)
                .contentType(MediaType.APPLICATION_JSON).content("{\"comment\":\"x\"}")) .andExpect(status().isForbidden());
        mvc.perform(get("/api/applications/me").header("Authorization", applicant)).andExpect(status().isOk())
                .andExpect(jsonPath("$[0].id").value(id));
        mvc.perform(get("/api/users").header("Authorization", admin)).andExpect(status().isOk());
        mvc.perform(delete("/api/products/{id}", productId).header("Authorization", admin)).andExpect(status().isNoContent());
        mvc.perform(get("/api/products")).andExpect(status().isOk()).andExpect(jsonPath("$").isEmpty());
        mvc.perform(get("/api/products").header("Authorization", admin)).andExpect(status().isOk())
                .andExpect(jsonPath("$[0].active").value(false));
        mvc.perform(post("/api/applications/{id}/submit", id).header("Authorization", applicant)).andExpect(status().isBadRequest());
        mvc.perform(get("/api/applications")).andExpect(status().isUnauthorized());
        mvc.perform(get("/api/applications")).andExpect(content().contentTypeCompatibleWith("application/problem+json"));
    }

    @Test void registrationAdminUpdatesAndRejectedDecision() throws Exception {
        mvc.perform(post("/api/auth/register").contentType(MediaType.APPLICATION_JSON)
                .content("{\"name\":\"New Applicant\",\"email\":\"new@example.test\",\"password\":\"safePassword123\"}"))
                .andExpect(status().isCreated()).andExpect(jsonPath("$.user.role").value("APPLICANT"));
        mvc.perform(post("/api/auth/register").contentType(MediaType.APPLICATION_JSON)
                .content("{\"name\":\"Duplicate\",\"email\":\"A@example.test\",\"password\":\"safePassword123\"}"))
                .andExpect(status().isConflict());
        Long target = users.findByEmailIgnoreCase("b@example.test").orElseThrow().id;
        mvc.perform(put("/api/users/{id}", target).header("Authorization", admin).contentType(MediaType.APPLICATION_JSON)
                .content("{\"name\":\"Team member\",\"role\":\"OFFICER\"}"))
                .andExpect(status().isOk()).andExpect(jsonPath("$.role").value("OFFICER"));
        mvc.perform(post("/api/products").header("Authorization", applicant).contentType(MediaType.APPLICATION_JSON)
                .content("{}")) .andExpect(status().isForbidden());
        mvc.perform(put("/api/products/{id}", productId).header("Authorization", admin).contentType(MediaType.APPLICATION_JSON)
                .content("{\"name\":\"Renamed\",\"minAmount\":1000,\"maxAmount\":100000,\"interestRate\":0,\"minTenureMonths\":1,\"maxTenureMonths\":12,\"active\":true}"))
                .andExpect(status().isOk()).andExpect(jsonPath("$.name").value("Renamed"));
        long id = create(applicant, 50000);
        mvc.perform(post("/api/applications/{id}/submit", id).header("Authorization", applicant)).andExpect(status().isOk());
        transition(id, officer, "review", "UNDER_REVIEW");
        transition(id, officer, "reject", "REJECTED");
        mvc.perform(get("/api/applications/{id}/schedule", id).header("Authorization", applicant)).andExpect(status().isBadRequest());
        mvc.perform(get("/api/applications").header("Authorization", officer).param("status", "REJECTED"))
                .andExpect(status().isOk()).andExpect(jsonPath("$[0].id").value(id));
    }

    @Test void submitAutoRejectAndTransitions() throws Exception {
        long lowIncome = create(applicant, 100);
        mvc.perform(post("/api/applications/{id}/submit", lowIncome).header("Authorization", applicant))
                .andExpect(status().isOk()).andExpect(jsonPath("$.status").value("REJECTED"))
                .andExpect(jsonPath("$.officerComment").isNotEmpty());
        long id = create(applicant, 50000);
        mvc.perform(post("/api/applications/{id}/submit", id).header("Authorization", applicant))
                .andExpect(status().isOk()).andExpect(jsonPath("$.status").value("SUBMITTED"));
        long duplicate = create(applicant, 50000);
        mvc.perform(post("/api/applications/{id}/submit", duplicate).header("Authorization", applicant))
                .andExpect(status().isOk()).andExpect(jsonPath("$.status").value("REJECTED"));
        mvc.perform(post("/api/applications/{id}/approve", id).header("Authorization", officer)
                .contentType(MediaType.APPLICATION_JSON).content("{\"comment\":\"Ok\"}")) .andExpect(status().isBadRequest());
        transition(id, officer, "review", "UNDER_REVIEW");
        mvc.perform(post("/api/applications/{id}/reject", id).header("Authorization", officer)
                .contentType(MediaType.APPLICATION_JSON).content("{\"comment\":\"\"}")) .andExpect(status().isBadRequest());
        transition(id, officer, "approve", "APPROVED");
        mvc.perform(post("/api/applications/{id}/approve", id).header("Authorization", officer)
                .contentType(MediaType.APPLICATION_JSON).content("{\"comment\":\"Again\"}")) .andExpect(status().isBadRequest());
        mvc.perform(put("/api/applications/{id}", id).header("Authorization", applicant)
                .contentType(MediaType.APPLICATION_JSON).content(application(50000))).andExpect(status().isBadRequest());
        var rows = schedules.findByApplicationIdOrderByInstallment(id);
        assertThat(rows).hasSize(12);
        assertThat(rows.stream().map(row -> row.principal).reduce(BigDecimal.ZERO, BigDecimal::add)).isEqualByComparingTo("12000.00");
        assertThat(rows.getLast().balance).isEqualByComparingTo("0.00");
        LocalDate approval = applications.findById(id).orElseThrow().decidedAt.atZone(ZoneOffset.UTC).toLocalDate();
        YearMonth next = YearMonth.from(approval).plusMonths(1);
        assertThat(rows.getFirst().dueDate).isEqualTo(next.atDay(Math.min(approval.getDayOfMonth(), next.lengthOfMonth())));
        mvc.perform(get("/api/applications/{id}/schedule", id).header("Authorization", applicant))
                .andExpect(status().isOk()).andExpect(jsonPath("$[0].installment").value(1));
    }
}
