import Layout from "@/layout";
import CreateEditForm from "../components/create-edit-form";
import IncidentsCard from "../components/incidents-card";
import { layoutFromStatusPage } from "../components/section-layout";
import { useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { getStatusPagesByIdOptions } from "@/api/@tanstack/react-query.gen";
import { LoadError } from "@/components/load-error";
import { useMonitorsByIds } from "@/hooks/useMonitorsByIds";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const EditStatusPageContent = () => {
  const { id: statusPageId } = useParams<{ id: string }>();
  const { t } = useLocalizedTranslation();

  const { data: statusPage, isLoading: statusPageIsLoading } = useQuery({
    ...getStatusPagesByIdOptions({ path: { id: statusPageId! } }),
    enabled: !!statusPageId,
  });

  const {
    monitors,
    isLoading: monitorsAreLoading,
    isError: monitorsFailed,
    refetch: refetchMonitors,
  } = useMonitorsByIds(statusPage?.data?.monitor_ids);

  if (statusPageIsLoading || monitorsAreLoading) {
    return (
      <Layout pageName={t("status_pages.edit_page_name")}>
        <div>{t("common.loading")}</div>
      </Layout>
    );
  }

  if (!statusPage?.data) {
    return (
      <Layout pageName={t("status_pages.edit_page_name")}>
        <div>{t("status_pages.messages.not_found")}</div>
      </Layout>
    );
  }

  if (monitorsFailed) {
    return (
      <Layout pageName={t("status_pages.edit_page_name")}>
        <LoadError onRetry={refetchMonitors} />
      </Layout>
    );
  }

  const statusPageData = statusPage?.data;

  return (
    <Layout description={t("status_pages.messages.update_description")} parent={{ title: t("navigation.status_pages"), to: "/status-pages" }} pageName={`${t("status_pages.edit_page_name")}: ${statusPageData.title}`}>
      <div className="flex flex-col gap-10">

        <IncidentsCard statusPageId={statusPageId!} />

        <CreateEditForm
          mode="edit"
          id={statusPageId}
          initialValues={{
            title: statusPageData.title || "",
            slug: statusPageData.slug || "",
            description: statusPageData.description || "",
            icon: statusPageData.icon || "",
            footer_text: statusPageData.footer_text || "",
            custom_css: statusPageData.custom_css || "",
            auto_refresh_interval: statusPageData?.auto_refresh_interval || 0,
            published: Boolean(statusPageData?.published),
            protected: Boolean(statusPageData?.password_protected),
            password: "",
            has_password: Boolean(statusPageData?.password_protected),
            show_locations: Boolean(statusPageData?.show_locations),
            domains: statusPageData.domains || [],
            // In the server's order, whatever order the monitors were read in
            ...layoutFromStatusPage(
              statusPageData.monitor_ids ?? [],
              statusPageData.sections,
              monitors.map((monitor) => ({ label: monitor.name || "", value: monitor.id || "" }))
            ),
          }}
        />
      </div>
    </Layout>
  );
};

export default EditStatusPageContent;
