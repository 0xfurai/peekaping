import Layout from "@/layout";
import { useNavigate } from "react-router-dom";
import CreateProxy from "../components/create-proxy";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";

const NewProxy = () => {
  const navigate = useNavigate();
  const workspacePath = useWorkspacePath();
  const { t } = useLocalizedTranslation();

  return (
    <Layout parent={{ title: t("navigation.proxies"), to: "/proxies" }} pageName={t("proxies.new.page_name")}>
      <CreateProxy onSuccess={() => navigate(workspacePath("/proxies"))} />
    </Layout>
  );
};

export default NewProxy;
