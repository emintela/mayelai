import { Suspense, lazy } from "react";
import { Routes, Route, Navigate, useParams } from "react-router-dom";
import { ThemeProvider } from "@/components/theme-provider";
import ProtectedLayout from "@/layouts/ProtectedLayout";
import OnSaveLayout from "@/onsave/OnSaveLayout";
import Welcome from "@/onsave/Welcome";
import Dashboard from "@/onsave/Dashboard";
import { Spinner } from "@/onsave/ui";

// Pages load when first opened, so the first screen downloads less. After a
// new release an open app may ask for a file that no longer exists: reload
// once to get the new version.
const RELOADED = "mayelai.chunkReload";
function page(load) {
  return lazy(() =>
    load().then(
      (m) => {
        try {
          sessionStorage.removeItem(RELOADED);
        } catch {
          /* ignore */
        }
        return m;
      },
      (err) => {
        let again = false;
        try {
          again = !sessionStorage.getItem(RELOADED);
          if (again) sessionStorage.setItem(RELOADED, "1");
        } catch {
          /* ignore */
        }
        if (again) {
          window.location.reload();
          return new Promise(() => {});
        }
        throw err;
      }
    )
  );
}
const SignInPage = page(() => import("@/pages/SignInPage"));
const SignUpPage = page(() => import("@/pages/SignUpPage"));
const PrivacyPage = page(() => import("@/pages/LegalPage").then((m) => ({ default: m.PrivacyPage })));
const TermsPage = page(() => import("@/pages/LegalPage").then((m) => ({ default: m.TermsPage })));
const LandingPage = page(() => import("@/pages/landing/LandingPage"));
const ChatPage = page(() => import("@/pages/chat/ChatPage"));
const WebSearchPage = page(() => import("@/pages/WebSearchPage"));
const SettingsPage = page(() => import("@/pages/SettingsPage"));
const NewLoanPage = page(() => import("@/pages/money/NewLoanPage"));
const LoanPage = page(() => import("@/pages/money/LoanPage"));
const PublicLoanPage = page(() => import("@/pages/money/PublicLoanPage"));
const CollectionsPage = page(() => import("@/pages/collections/CollectionsPage"));
const NewCollectionPage = page(() => import("@/pages/collections/NewCollectionPage"));
const CollectionPage = page(() => import("@/pages/collections/CollectionPage"));
const PublicCollectionPage = page(() => import("@/pages/collections/PublicCollectionPage"));
const Home = page(() => import("@/onsave/Home"));
const FinPage = page(() => import("@/onsave/fin/FinPage"));
const BudgetPage = page(() => import("@/onsave/fin/BudgetPage"));
const AlertsPage = page(() => import("@/onsave/fin/AlertsPage"));
const DebtPage = page(() => import("@/onsave/fin/DebtPage"));
const InvestPage = page(() => import("@/onsave/fin/InvestPage"));
const IncomePage = page(() => import("@/onsave/fin/IncomePage"));
const CreditPage = page(() => import("@/onsave/fin/CreditPage"));
const ScamPage = page(() => import("@/onsave/fin/ScamPage"));
const LearnPage = page(() => import("@/onsave/fin/LearnPage"));
const DealsPage = page(() => import("@/onsave/fin/ToolPages").then((m) => ({ default: m.DealsPage })));
const RemitPage = page(() => import("@/onsave/fin/ToolPages").then((m) => ({ default: m.RemitPage })));
const SubscriptionsPage = page(() => import("@/onsave/fin/ToolPages").then((m) => ({ default: m.SubscriptionsPage })));
const Groups = page(() => import("@/onsave/Groups"));
const GroupDetail = page(() => import("@/onsave/GroupDetail"));
const GroupChat = page(() => import("@/onsave/GroupChat"));
const Pay = page(() => import("@/onsave/Pay"));
const Create = page(() => import("@/onsave/Create"));
const Activity = page(() => import("@/onsave/Activity"));
const Me = page(() => import("@/onsave/Me"));
const Invite = page(() => import("@/onsave/Invite"));
const FamilyMoney = page(() => import("@/onsave/FamilyMoney"));
const MoneyHome = page(() => import("@/onsave/money/MoneyHome"));
const MoneyFlow = page(() => import("@/onsave/money/MoneyFlow"));
const RequestDetail = page(() => import("@/onsave/money/RequestDetail"));
const RequestReply = page(() => import("@/onsave/money/RequestReply"));
const Ask = page(() => import("@/onsave/ask/Ask"));

// Old Likelemba addresses now open in onSave.
function OldGroup() {
  const { id } = useParams();
  return <Navigate to={`/onsave/groups/${id}`} replace />;
}

// Money and Collections now live inside onSave; old addresses still work.
function MovedToOnSave({ base }) {
  const { id } = useParams();
  return <Navigate to={`/onsave/${base}${id ? `/${id}` : ""}`} replace />;
}

function App() {
  return (
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem>
      <Suspense fallback={<Spinner />}>
      <Routes>
        <Route path="/" element={<LandingPage />} />
        <Route path="/sign-in/*" element={<SignInPage />} />
        <Route path="/sign-up/*" element={<SignUpPage />} />
        <Route path="/privacy" element={<PrivacyPage />} />
        <Route path="/terms" element={<TermsPage />} />
        {/* Shared loan link: public, no account */}
        <Route path="/l/:token" element={<PublicLoanPage />} />
        <Route path="/c/:token" element={<PublicCollectionPage />} />
        <Route path="/g/:token" element={<Invite />} />
        {/* Money request link: answer without an account */}
        <Route path="/r/:token" element={<RequestReply />} />
        {/* onSave: the likelemba app (its own mobile layout, no chat sidebar) */}
        <Route path="/onsave/welcome" element={<Welcome />} />
        <Route path="/onsave" element={<OnSaveLayout />}>
          <Route index element={<Dashboard />} />
          <Route path="save" element={<Home />} />
          <Route path="fin" element={<FinPage />} />
          <Route path="budget" element={<BudgetPage />} />
          <Route path="alerts" element={<AlertsPage />} />
          <Route path="debt" element={<DebtPage />} />
          <Route path="invest" element={<InvestPage />} />
          <Route path="income" element={<IncomePage />} />
          <Route path="credit" element={<CreditPage />} />
          <Route path="scams" element={<ScamPage />} />
          <Route path="learn" element={<LearnPage />} />
          <Route path="deals" element={<DealsPage />} />
          <Route path="subscriptions" element={<SubscriptionsPage />} />
          <Route path="remit" element={<RemitPage />} />
          <Route path="groups" element={<Groups />} />
          <Route path="groups/:id" element={<GroupDetail />} />
          <Route path="groups/:id/chat" element={<GroupChat />} />
          <Route path="groups/:id/pay" element={<Pay />} />
          <Route path="new" element={<Create />} />
          <Route path="activity" element={<Activity />} />
          <Route path="me" element={<Me />} />
          {/* Money and Collections, as part of onSave */}
          <Route path="ask/:conversationId?" element={<Ask />} />
          <Route path="money" element={<MoneyHome />} />
          <Route path="money/send" element={<MoneyFlow />} />
          <Route path="money/requests/:id" element={<RequestDetail />} />
          <Route element={<FamilyMoney />}>
            <Route path="money/new" element={<NewLoanPage />} />
            <Route path="money/:id" element={<LoanPage />} />
            <Route path="collections" element={<CollectionsPage />} />
            <Route path="collections/new" element={<NewCollectionPage />} />
            <Route path="collections/:id" element={<CollectionPage />} />
          </Route>
        </Route>
        <Route path="/money" element={<MovedToOnSave base="money" />} />
        <Route path="/money/:id" element={<MovedToOnSave base="money" />} />
        <Route path="/collections" element={<MovedToOnSave base="collections" />} />
        <Route path="/collections/:id" element={<MovedToOnSave base="collections" />} />
        <Route path="/likelemba" element={<Navigate to="/onsave" replace />} />
        <Route path="/likelemba/new" element={<Navigate to="/onsave/new" replace />} />
        <Route path="/likelemba/:id" element={<OldGroup />} />
        <Route element={<ProtectedLayout />}>
          <Route path="/dashboard" element={<Navigate to="/onsave" replace />} />
          {/* One route with an optional id so the page isn't remounted when a new chat gets its URL */}
          <Route path="/chat/:conversationId?" element={<ChatPage />} />
          <Route path="/websearch" element={<WebSearchPage />} />
          <Route path="/settings" element={<SettingsPage />} />
        </Route>
      </Routes>
      </Suspense>
    </ThemeProvider>
  );
}

export default App;
